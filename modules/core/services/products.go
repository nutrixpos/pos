// Package services contains the business logic of the core module of nutrix.
//
// It implements the required interfaces for the core module of nutrix.
//
// The services in this package are used to interact with the database using the
// models package, and to interact with the outside world using the dto package.
package services

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/nutrixpos/pos/common"
	"github.com/nutrixpos/pos/common/config"
	"github.com/nutrixpos/pos/common/customerrors"
	"github.com/nutrixpos/pos/common/helpers"
	"github.com/nutrixpos/pos/common/logger"
	"github.com/nutrixpos/pos/modules/core/dto"
	"github.com/nutrixpos/pos/modules/core/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// RecipeService provides methods to manage recipes, including logging and configuration.
type RecipeService struct {
	Logger logger.ILogger
	Config config.Config
}

func (rs *RecipeService) Waste(product_id string, quantity float64, order_id string, reason string, is_consume bool, orderItem models.OrderItem, user_id string) (err error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return err
	}

	ctx := context.Background()

	if is_consume {
		filter := bson.M{"id": product_id}
		// Define the update operation
		update := bson.M{
			"$inc": bson.M{
				"ready": -quantity,
			},
		}

		_, err = client.Database(rs.Config.Databases[0].Database).Collection("recipes").UpdateOne(context.Background(), filter, update)
		if err != nil {
			return err
		}
	}

	log_product_waste := models.LogProductWaste{
		Log: models.Log{
			Type:   "product_waste",
			Date:   time.Now(),
			Id:     primitive.NewObjectID().Hex(),
			UserId: user_id,
		},
		Quantity:    quantity,
		Reason:      reason,
		ProductId:   product_id,
		OrderId:     order_id,
		OrderItemId: orderItem.Id,
		Item:        orderItem,
	}

	logs_collection := client.Database(rs.Config.Databases[0].Database).Collection("logs")
	_, err = logs_collection.InsertOne(ctx, log_product_waste)

	if err != nil {
		return err
	}

	return nil
}

func (rs *RecipeService) Increase(product_id string, quantity float64, source string, order_id string, user_id string) (err error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return err
	}

	ctx := context.Background()

	filter := bson.M{"id": product_id}
	// Define the update operation
	update := bson.M{
		"$inc": bson.M{
			"ready": quantity,
		},
	}

	_, err = client.Database(rs.Config.Databases[0].Database).Collection("recipes").UpdateOne(context.Background(), filter, update)
	if err != nil {
		return err
	}

	log_product_increase := models.LogProductIncrease{
		Log: models.Log{
			Type:   "product_increase",
			Date:   time.Now(),
			Id:     primitive.NewObjectID().Hex(),
			UserId: user_id,
		},
		Quantity: quantity,
		Source:   source,
		OrderId:  order_id,
	}

	logs_collection := client.Database(rs.Config.Databases[0].Database).Collection("logs")
	_, err = logs_collection.InsertOne(ctx, log_product_increase)

	if err != nil {
		return err
	}

	return nil
}

func (rs *RecipeService) GetProduct(product_id string) (product models.Product, err error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return product, err
	}

	ctx := context.Background()

	collection := client.Database(rs.Config.Databases[0].Database).Collection("recipes")
	err = collection.FindOne(ctx, bson.M{"id": product_id}).Decode(&product)
	if err != nil {
		return product, err
	}

	return product, nil
}

// UpdateProduct updates a product in the database.
//
// It takes a product and updates it in the database.
//
// If the product is not found, it will return an error.
func (rs *RecipeService) UpdateProduct(product_id string, product models.Product) (err error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return err
	}

	ctx := context.Background()

	collection := client.Database(rs.Config.Databases[0].Database).Collection("recipes")

	_, err = collection.UpdateOne(
		ctx,
		bson.M{"id": product_id},
		bson.M{
			"$set": bson.M{
				"name":                         product.Name,
				"materials":                    product.Materials,
				"sub_products":                 product.SubProducts,
				"ready":                        product.Ready,
				"recipeId":                     product.Id,
				"price":                        product.Price,
				"image_url":                    product.ImageURL,
				"enable_inventory_consumption": product.EnableInventoryConsumption,
				"enable_fixed_cost":            product.EnableFixedCost,
				"fixed_cost":                   product.FixedCost,
			},
		},
	)

	return err
}

// DeleteProduct deletes a product from the database.
//
// It takes a product_id and deletes it from the database.
func (rs *RecipeService) DeleteProduct(product_id string) (err error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return err
	}

	ctx := context.Background()

	recipes := client.Database(rs.Config.Databases[0].Database).Collection("recipes")
	categories := client.Database(rs.Config.Databases[0].Database).Collection("categories")

	var product models.Product
	err = recipes.FindOne(ctx, bson.M{"id": product_id}).Decode(&product)
	if err == mongo.ErrNoDocuments {
		// The recipe is already gone; still clear any dangling category refs.
		return rs.SetProductCategories(product_id, "", nil)
	}
	if err != nil {
		return err
	}

	member_ids, err := rs.productCategoryIDs(ctx, categories, product_id)
	if err != nil {
		return err
	}

	if err := rs.SetProductCategories(product_id, "", nil); err != nil {
		rs.Logger.Error(err.Error())
		return err
	}

	if _, err := recipes.DeleteOne(ctx, bson.M{"id": product_id}); err != nil {
		if restoreErr := rs.SetProductCategories(product_id, product.Name, member_ids); restoreErr != nil {
			rs.Logger.Error("failed to restore category membership after delete failure: " + restoreErr.Error())
		}
		return err
	}

	return nil

}

// productCategoryIDs returns the ids of the categories that reference the
// given product.
func (rs *RecipeService) productCategoryIDs(ctx context.Context, collection *mongo.Collection, product_id string) ([]string, error) {
	cursor, err := collection.Find(ctx, bson.M{"products.id": product_id})
	if err != nil {
		return nil, err
	}
	defer func() { _ = cursor.Close(ctx) }()

	ids := make([]string, 0)
	for cursor.Next(ctx) {
		var category models.Category
		if err := cursor.Decode(&category); err != nil {
			return nil, err
		}
		ids = append(ids, category.Id)
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}

	return ids, nil
}

// GetProductCategoryIDs returns the ids of the categories that reference the
// given product.
func (rs *RecipeService) GetProductCategoryIDs(product_id string) ([]string, error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return nil, err
	}

	ctx := context.Background()
	categories := client.Database(rs.Config.Databases[0].Database).Collection("categories")

	return rs.productCategoryIDs(ctx, categories, product_id)
}

// InsertNew inserts a new product into the database.
//
// It takes a product and inserts it into the database.
// It returns an error if the product could not be inserted.
func (rs *RecipeService) InsertNew(product models.Product) (afterInsert models.Product, err error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return afterInsert, err
	}

	ctx := context.Background()

	collection := client.Database(rs.Config.Databases[0].Database).Collection("recipes")

	product.Id = primitive.NewObjectID().Hex()

	result, err := collection.InsertOne(ctx, product)
	if err != nil {
		return afterInsert, err
	}

	err = collection.FindOne(ctx, bson.M{"_id": result.InsertedID}).Decode(&afterInsert)
	if err != nil {
		return afterInsert, err
	}

	return afterInsert, err
}

type GetProductsParams struct {
	// PageNumber sets the first index of the record to begin with in the select transaction
	PageNumber int
	// PageSize sets the limit of the number of desired rows
	PageSize int
	// Search is a text that the function should use to search for products that has a title contains the contians string
	Search string
	// ExcludeIDs lists product ids that should be omitted from the result.
	ExcludeIDs []string
}

// GetProducts retrieves a list of products from the database.
func (rs *RecipeService) GetProducts(params GetProductsParams) (products []models.Product, totalRecords int64, err error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		rs.Logger.Error(err.Error())
		return products, totalRecords, err
	}

	ctx := context.Background()

	db := client.Database(rs.Config.Databases[0].Database)
	collection := db.Collection("recipes")
	findOptions := options.Find()
	findOptions.SetSort(bson.D{{Key: "name", Value: 1}, {Key: "_id", Value: 1}})
	findOptions.SetSkip(int64((params.PageNumber - 1) * params.PageSize))
	findOptions.SetLimit(int64(params.PageSize))

	filter := bson.M{}
	if params.Search != "" {
		filter["name"] = bson.M{
			"$regex": fmt.Sprintf("(?i).*%s.*", regexp.QuoteMeta(params.Search)),
		}
	}
	if len(params.ExcludeIDs) > 0 {
		filter["id"] = bson.M{"$nin": params.ExcludeIDs}
	}

	totalRecords, err = collection.CountDocuments(ctx, filter)
	if err != nil {
		rs.Logger.Error(err.Error())
		return products, totalRecords, err
	}

	cursor, err := collection.Find(ctx, filter, findOptions)
	if err != nil {
		rs.Logger.Error(err.Error())
		return products, totalRecords, err
	}
	defer func() { _ = cursor.Close(ctx) }()
	for cursor.Next(context.Background()) {
		var product models.Product
		if err := cursor.Decode(&product); err != nil {
			return products, totalRecords, err
		}

		for index, sub_product := range product.SubProducts {

			err = collection.FindOne(ctx, bson.M{"id": sub_product.Id}, options.FindOne()).Decode(&sub_product)
			if err != nil {
				return products, totalRecords, err
			}
			product.SubProducts[index].Name = sub_product.Name
		}

		products = append(products, product)
	}

	if err := rs.attachProductCategories(ctx, db, products); err != nil {
		rs.Logger.Error(err.Error())
		return products, totalRecords, err
	}

	return products, totalRecords, err
}

// attachProductCategories fills Product.Categories for the given products by
// looking up the categories that reference them.
func (rs *RecipeService) attachProductCategories(ctx context.Context, db *mongo.Database, products []models.Product) error {
	if len(products) == 0 {
		return nil
	}

	ids := make([]string, 0, len(products))
	productByID := make(map[string]*models.Product, len(products))
	for i := range products {
		ids = append(ids, products[i].Id)
		productByID[products[i].Id] = &products[i]
	}

	cursor, err := db.Collection("categories").Find(ctx, bson.M{"products.id": bson.M{"$in": ids}})
	if err != nil {
		return err
	}
	defer func() { _ = cursor.Close(ctx) }()

	for cursor.Next(ctx) {
		var category models.Category
		if err := cursor.Decode(&category); err != nil {
			return err
		}
		for _, reference := range category.Products {
			product, ok := productByID[reference.Id]
			if !ok {
				continue
			}
			product.Categories = append(product.Categories, models.ProductCategory{
				Id:   category.Id,
				Name: category.Name,
			})
		}
	}

	if err := cursor.Err(); err != nil {
		return err
	}

	for i := range products {
		sort.Slice(products[i].Categories, func(a, b int) bool {
			return products[i].Categories[a].Name < products[i].Categories[b].Name
		})
	}

	return nil
}

// categoryMembershipUpdateAttempts bounds the optimistic conflict retries used
// when updating a category's product memberships.
const categoryMembershipUpdateAttempts = 5

// categoryWriteMu serializes category membership read-modify-write cycles
// within this process so concurrent saves cannot clobber each other.
var categoryWriteMu sync.Mutex

// ValidateCategories normalizes the given category ids and verifies that every
// non-empty id exists without changing any membership. An empty selection is
// valid and returns an empty slice.
func (rs *RecipeService) ValidateCategories(category_ids []string) ([]string, error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return nil, err
	}

	ctx := context.Background()
	collection := client.Database(rs.Config.Databases[0].Database).Collection("categories")

	selected := make(map[string]struct{}, len(category_ids))
	for _, category_id := range category_ids {
		if category_id != "" {
			selected[category_id] = struct{}{}
		}
	}

	if len(selected) == 0 {
		return []string{}, nil
	}

	ids := make([]string, 0, len(selected))
	for category_id := range selected {
		ids = append(ids, category_id)
	}

	selected_cursor, err := collection.Find(ctx, bson.M{"id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	found := make(map[string]struct{}, len(selected))
	for selected_cursor.Next(ctx) {
		var category models.Category
		if err := selected_cursor.Decode(&category); err != nil {
			_ = selected_cursor.Close(ctx)
			return nil, err
		}
		found[category.Id] = struct{}{}
	}
	if err := selected_cursor.Err(); err != nil {
		_ = selected_cursor.Close(ctx)
		return nil, err
	}
	_ = selected_cursor.Close(ctx)

	for category_id := range selected {
		if _, ok := found[category_id]; !ok {
			return nil, fmt.Errorf("category %s not found", category_id)
		}
	}

	sort.Strings(ids)
	return ids, nil
}

// SetProductCategories makes the given product a member of exactly the selected
// categories. The categories collection stores product references, so this
// rewrites each affected category's products array in Go (FerretDB does not
// support $pull with a query predicate) using conditional writes so concurrent
// saves cannot overwrite each other's membership changes.
func (rs *RecipeService) SetProductCategories(product_id string, product_name string, category_ids []string) error {
	categoryWriteMu.Lock()
	defer categoryWriteMu.Unlock()

	selected_ids, err := rs.ValidateCategories(category_ids)
	if err != nil {
		return err
	}

	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return err
	}

	ctx := context.Background()
	collection := client.Database(rs.Config.Databases[0].Database).Collection("categories")

	selected := make(map[string]struct{}, len(selected_ids))
	for _, category_id := range selected_ids {
		selected[category_id] = struct{}{}
	}

	affected := make(map[string]struct{}, len(selected))
	for category_id := range selected {
		affected[category_id] = struct{}{}
	}

	current_cursor, err := collection.Find(ctx, bson.M{"products.id": product_id})
	if err != nil {
		return err
	}
	for current_cursor.Next(ctx) {
		var category models.Category
		if err := current_cursor.Decode(&category); err != nil {
			_ = current_cursor.Close(ctx)
			return err
		}
		affected[category.Id] = struct{}{}
	}
	if err := current_cursor.Err(); err != nil {
		_ = current_cursor.Close(ctx)
		return err
	}
	_ = current_cursor.Close(ctx)

	for category_id := range affected {
		_, is_selected := selected[category_id]
		if err := rs.updateCategoryMembership(ctx, collection, category_id, product_id, product_name, is_selected); err != nil {
			return err
		}
	}

	return nil
}

// updateCategoryMembership applies one product's membership to a category using
// a compare-and-set loop on the previous products array.
func (rs *RecipeService) updateCategoryMembership(ctx context.Context, collection *mongo.Collection, category_id string, product_id string, product_name string, selected bool) error {
	for attempt := 0; attempt < categoryMembershipUpdateAttempts; attempt++ {
		var category models.Category
		err := collection.FindOne(ctx, bson.M{"id": category_id}).Decode(&category)
		if err == mongo.ErrNoDocuments {
			return nil
		}
		if err != nil {
			return err
		}

		products := make([]models.Product, 0, len(category.Products)+1)
		contains_product := false
		changed := false

		for _, reference := range category.Products {
			if reference.Id != product_id {
				products = append(products, reference)
				continue
			}

			contains_product = true
			if selected {
				if reference.Name != product_name {
					changed = true
				}
				reference.Name = product_name
				products = append(products, reference)
			} else {
				changed = true
			}
		}

		if selected && !contains_product {
			products = append(products, models.Product{Id: product_id, Name: product_name})
			changed = true
		}

		if !changed {
			return nil
		}

		result, err := collection.UpdateOne(ctx,
			bson.M{"id": category_id, "products": category.Products},
			bson.M{"$set": bson.M{"products": products}},
		)
		if err != nil {
			return err
		}
		if result.MatchedCount > 0 {
			return nil
		}
	}

	return fmt.Errorf("failed to update category %s after %d attempts", category_id, categoryMembershipUpdateAttempts)
}

// ConsumeFromReady consumes a quantity from the ready stock of a product.
func (rs *RecipeService) ConsumeFromReady(product_id string, quantity float64) error {
	ctx := context.Background()
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return err
	}

	var product models.Product
	err = client.Database(rs.Config.Databases[0].Database).Collection("recipes").FindOne(ctx, bson.M{"id": product_id}).Decode(&product)
	if err != nil {
		return err
	}

	ready := product.Ready

	if ready < quantity {
		return customerrors.ErrInsufficientReady
	}

	ready -= quantity

	_, err = client.Database(rs.Config.Databases[0].Database).Collection("recipes").UpdateOne(
		context.Background(),
		bson.M{"id": product_id},
		bson.M{
			"$set": bson.M{"ready": ready},
		},
	)

	if err != nil {
		return err
	}

	return nil
}

// FillRecipeDesign fills the recipe design for an order item with its product and sub products.
func (rs *RecipeService) FillRecipeDesign(item models.OrderItem) (models.OrderItem, error) {

	self_recipe, err := rs.GetRecipeTree(item.Product.Id)
	if err != nil {
		return item, err
	}

	item.Product = self_recipe

	for i, subrecipe := range item.SubItems {
		sub_item_recipe, err := rs.FillRecipeDesign(subrecipe)
		if err != nil {
			return item, err
		}
		item.SubItems[i] = sub_item_recipe
	}

	return item, err

}

// GetRecipeMaterials returns all materials for a given recipe.
func (rs *RecipeService) GetRecipeMaterials(recipe_id string) (materials []models.Material, err error) {
	ctx := context.Background()
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		log.Fatal(err)
	}

	var recipe models.Product

	err = client.Database(rs.Config.Databases[0].Database).Collection("recipes").FindOne(ctx, bson.M{"id": recipe_id}).Decode(&recipe)
	if err != nil {
		return materials, err
	}

	return recipe.Materials, nil
}

// GetRecipeTree returns the recipe tree for a given recipe_id.
func (rs *RecipeService) GetRecipeTree(recipe_id string) (tree models.Product, err error) {
	ctx := context.Background()
	self_materials := []models.Material{}

	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		log.Fatal(err)
	}

	var recipe models.Product

	err = client.Database(rs.Config.Databases[0].Database).Collection("recipes").FindOne(ctx, bson.M{"id": recipe_id}).Decode(&recipe)
	if err != nil {
		rs.Logger.Error("GetRecipeTree@getting recipe" + err.Error())
		return tree, err
	}

	for _, material := range recipe.Materials {

		var db_component models.Material
		err = client.Database(rs.Config.Databases[0].Database).Collection("materials").FindOne(context.Background(), bson.M{"id": material.Id}).Decode(&db_component)
		if err != nil {
			return tree, err
		}

		valid_entries := []models.MaterialEntry{}
		for _, entry := range db_component.Entries {
			if entry.Quantity > 0 {
				valid_entries = append(valid_entries, entry)
			}
		}

		self_materials = append(self_materials, models.Material{
			Id:       material.Id,
			Name:     db_component.Name,
			Quantity: material.Quantity,
			Entries:  valid_entries,
			Unit:     db_component.Unit,
		})
	}

	for _, sub_product := range recipe.SubProducts {
		sub_recipe, err := rs.GetRecipeTree(sub_product.Id)
		if err != nil {
			return tree, err
		}

		//TODO - Fix Quantity vs Ready from Product
		sub_recipe.Quantity = float64(sub_product.Quantity)
		tree.SubProducts = append(tree.SubProducts, sub_recipe)
	}

	tree.Materials = self_materials
	tree.Id = recipe_id
	tree.Name = recipe.Name
	tree.Quantity = recipe.Quantity
	tree.Price = recipe.Price
	tree.Ready = recipe.Ready

	return tree, nil
}

// GetReadyNumber returns the ready number of a given recipe
func (rs *RecipeService) GetReadyNumber(recipe_id string) (ready float64, err error) {
	ctx := context.Background()
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		log.Fatal(err)
	}

	var product models.Product
	err = client.Database(rs.Config.Databases[0].Database).Collection("recipes").FindOne(ctx, bson.M{"id": recipe_id}).Decode(&product)
	if err != nil {
		return ready, err
	}

	ready = product.Ready

	return ready, nil
}

// availabilityDBConcurrency bounds how many availability queries run at once
// so a large category cannot exhaust the shared database connection pool.
const availabilityDBConcurrency = 8

// materialAvailability returns the total quantity across a material's entries.
func (rs *RecipeService) materialAvailability(ctx context.Context, materialID string, db *mongo.Database, throttle helpers.ThrottleFunc) (float64, error) {
	var material models.Material
	err := throttle(ctx, func() error {
		return db.Collection("materials").FindOne(ctx, bson.M{"id": materialID}).Decode(&material)
	})
	if err != nil {
		return 0, err
	}

	amount := 0.0
	for _, entry := range material.Entries {
		if entry.Quantity > 0 {
			amount += entry.Quantity
		}
	}

	return amount, nil
}

// CheckRecipesAvailability checks the availability of a list of recipes.
func (rs *RecipeService) CheckRecipesAvailability(ctx context.Context, recipeIDs []string) ([]dto.RecipeAvailability, error) {
	client, err := common.GetDatabaseClient(rs.Logger, &rs.Config)
	if err != nil {
		return nil, err
	}

	db := client.Database(rs.Config.Databases[0].Database)
	throttle := helpers.Throttle(availabilityDBConcurrency)

	return rs.checkRecipesAvailability(ctx, recipeIDs, db, throttle)
}

func (rs *RecipeService) checkRecipesAvailability(ctx context.Context, recipeIDs []string, db *mongo.Database, throttle helpers.ThrottleFunc) ([]dto.RecipeAvailability, error) {
	if len(recipeIDs) == 0 {
		return []dto.RecipeAvailability{}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	availabilities := make([]dto.RecipeAvailability, len(recipeIDs))

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)

	for index, recipeID := range recipeIDs {
		wg.Add(1)
		go func(index int, recipeID string) {
			defer wg.Done()

			availability, err := rs.recipeAvailability(ctx, recipeID, db, throttle)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				mu.Unlock()
				return
			}

			availabilities[index] = availability
		}(index, recipeID)
	}

	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	return availabilities, nil
}

func (rs *RecipeService) recipeAvailability(ctx context.Context, recipeID string, db *mongo.Database, throttle helpers.ThrottleFunc) (dto.RecipeAvailability, error) {
	var recipe models.Product
	err := throttle(ctx, func() error {
		return db.Collection("recipes").FindOne(ctx, bson.M{"id": recipeID}).Decode(&recipe)
	})
	if err != nil {
		return dto.RecipeAvailability{}, err
	}

	var recipeAvailability dto.RecipeAvailability
	recipeAvailability.ComponentRequirements = make(map[string]float64)

	self_component_requirements := make(map[string]float64)
	materials_inventory := make(map[string]float64)

	var lowest_available float64

	subrecipe_availability := []dto.RecipeAvailability{}

	for _, material := range recipe.Materials {
		if err := ctx.Err(); err != nil {
			return dto.RecipeAvailability{}, err
		}

		self_component_requirements[material.Id] = float64(material.Quantity)
		recipeAvailability.ComponentRequirements[material.Id] += self_component_requirements[material.Id]

		component_amount, err := rs.materialAvailability(ctx, material.Id, db, throttle)
		if err != nil {
			return dto.RecipeAvailability{}, err
		}

		materials_inventory[material.Id] = component_amount
	}

	for _, product := range recipe.SubProducts {
		self_component_requirements[product.Id] = float64(product.Quantity)
		subrecipe_available, err := rs.checkRecipesAvailability(ctx, []string{product.Id}, db, throttle)
		if err != nil {
			return dto.RecipeAvailability{}, err
		}
		if len(subrecipe_available) == 0 {
			continue
		}

		subrecipe_availability = append(subrecipe_availability, dto.RecipeAvailability{
			RecipeId:              product.Id,
			Ready:                 subrecipe_available[0].Ready,
			ComponentRequirements: subrecipe_available[0].ComponentRequirements,
		})
	}

	satisfied := false
	for _, sra := range subrecipe_availability {
		for k, v := range sra.ComponentRequirements {
			recipeAvailability.ComponentRequirements[k] += v * self_component_requirements[sra.RecipeId]
		}
	}

	for !satisfied {
		if err := ctx.Err(); err != nil {
			return dto.RecipeAvailability{}, err
		}

		satisfied = true
		temp_component_requirements := make(map[string]float64)
		temp_component_inventory := make(map[string]float64)

		for k, v := range recipeAvailability.ComponentRequirements {
			temp_component_requirements[k] = v
		}

		for k, v := range materials_inventory {
			temp_component_inventory[k] = v
		}

		for index, subrecipe := range subrecipe_availability {
			if subrecipe.Ready > 0 {
				satisfied = false

				subrecipe_reminder := 0.0

				if self_component_requirements[subrecipe.RecipeId] > subrecipe.Ready {
					subrecipe_reminder = self_component_requirements[subrecipe.RecipeId] - subrecipe.Ready
				}

				for component_id, value := range subrecipe.ComponentRequirements {
					if _, ok := temp_component_requirements[component_id]; ok {
						temp_component_requirements[component_id] -= value * (self_component_requirements[subrecipe.RecipeId] - subrecipe_reminder)
					}
				}

				subrecipe_availability[index].Ready -= self_component_requirements[subrecipe.RecipeId] - subrecipe_reminder
			}
		}

		increase_availability := false
		for k, v := range temp_component_requirements {
			if temp_component_inventory[k] >= v {
				temp_component_inventory[k] -= v
				increase_availability = true
			}
		}

		if increase_availability && !satisfied {
			recipeAvailability.Available += 1
			for k, v := range temp_component_inventory {
				materials_inventory[k] = v
			}
		}
	}

	for index, ingredient := range recipe.Materials {
		if index == 0 {
			lowest_available = materials_inventory[ingredient.Id] / recipeAvailability.ComponentRequirements[ingredient.Id]
		}

		if materials_inventory[ingredient.Id]/recipeAvailability.ComponentRequirements[ingredient.Id] < lowest_available {
			lowest_available = materials_inventory[ingredient.Id] / recipeAvailability.ComponentRequirements[ingredient.Id]
		}
	}

	recipeAvailability.RecipeId = recipeID
	recipeAvailability.Available += lowest_available + recipe.Ready
	recipeAvailability.Ready = recipe.Ready

	return recipeAvailability, nil
}
