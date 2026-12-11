package services

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/nutrixpos/pos/common/customerrors"
	"github.com/nutrixpos/pos/internal/testutil"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

func newRecipeService(env *testutil.TestEnv) *RecipeService {
	return &RecipeService{Logger: env.Logger, Config: env.Config}
}

func TestRecipeService_CRUD(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	created, err := svc.InsertNew(models.Product{Name: "Pizza", Price: 12, Quantity: 1})
	require.NoError(t, err)
	require.NotEmpty(t, created.Id)

	got, err := svc.GetProduct(created.Id)
	require.NoError(t, err)
	assert.Equal(t, "Pizza", got.Name)

	require.NoError(t, svc.UpdateProduct(created.Id, models.Product{Name: "Pizza XL", Price: 15}))
	got, err = svc.GetProduct(created.Id)
	require.NoError(t, err)
	assert.Equal(t, "Pizza XL", got.Name)
	assert.Equal(t, 15.0, got.Price)

	products, total, err := svc.GetProducts(GetProductsParams{PageNumber: 1, PageSize: 10, Search: "Pizza"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, products, 1)

	require.NoError(t, svc.DeleteProduct(created.Id))
	_, err = svc.GetProduct(created.Id)
	assert.Error(t, err)
}

func TestRecipeService_ReadyAndConsume(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	created, err := svc.InsertNew(models.Product{Name: "Pizza", Price: 12, Ready: 5})
	require.NoError(t, err)

	ready, err := svc.GetReadyNumber(created.Id)
	require.NoError(t, err)
	assert.Equal(t, 5.0, ready)

	require.NoError(t, svc.ConsumeFromReady(created.Id, 2))
	ready, err = svc.GetReadyNumber(created.Id)
	require.NoError(t, err)
	assert.Equal(t, 3.0, ready)

	assert.ErrorIs(t, svc.ConsumeFromReady(created.Id, 100), customerrors.ErrInsufficientReady)
}

func TestRecipeService_WasteAndIncrease(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	created, err := svc.InsertNew(models.Product{Name: "Pizza", Price: 12, Ready: 5})
	require.NoError(t, err)

	require.NoError(t, svc.Waste(created.Id, 2, "o-1", "expired", true, models.OrderItem{Id: "i-1"}, "user"))
	ready, err := svc.GetReadyNumber(created.Id)
	require.NoError(t, err)
	assert.Equal(t, 3.0, ready)

	require.NoError(t, svc.Increase(created.Id, 4, "restock", "o-1", "user"))
	ready, err = svc.GetReadyNumber(created.Id)
	require.NoError(t, err)
	assert.Equal(t, 7.0, ready)
}

func TestRecipeService_GetRecipeTree(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	insertMaterial(t, env, models.Material{
		Id:      "mat-tree",
		Name:    "Flour",
		Unit:    "kg",
		Entries: []models.MaterialEntry{{Id: "e1", Quantity: 3}},
	})
	created, err := svc.InsertNew(models.Product{
		Name:      "Pizza",
		Price:     12,
		Materials: []models.Material{{Id: "mat-tree", Quantity: 2}},
	})
	require.NoError(t, err)

	tree, err := svc.GetRecipeTree(created.Id)
	require.NoError(t, err)
	require.Len(t, tree.Materials, 1)
	assert.Equal(t, "Flour", tree.Materials[0].Name)
	assert.Len(t, tree.Materials[0].Entries, 1)
}

func TestRecipeService_CheckRecipesAvailability(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	insertMaterial(t, env, models.Material{
		Id:      "mat-avail",
		Name:    "Flour",
		Unit:    "kg",
		Entries: []models.MaterialEntry{{Id: "e1", Quantity: 10, PurchaseQuantity: 10, PurchasePrice: 10}},
	})
	created, err := svc.InsertNew(models.Product{
		Name:      "Pizza",
		Price:     12,
		Materials: []models.Material{{Id: "mat-avail", Quantity: 2}},
	})
	require.NoError(t, err)

	availabilities, err := svc.CheckRecipesAvailability(context.Background(), []string{created.Id})
	require.NoError(t, err)
	require.Len(t, availabilities, 1)
	assert.Equal(t, created.Id, availabilities[0].RecipeId)
}

func TestRecipeService_CheckRecipesAvailability_ManyRecipes(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	insertMaterial(t, env, models.Material{
		Id:      "mat-many",
		Name:    "Flour",
		Unit:    "kg",
		Entries: []models.MaterialEntry{{Id: "e1", Quantity: 10000, PurchaseQuantity: 10000, PurchasePrice: 10}},
	})

	const count = 200
	ids := make([]string, 0, count)
	docs := make([]interface{}, 0, count)
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("recipe-%03d", i)
		ids = append(ids, id)
		docs = append(docs, models.Product{
			Id:                         id,
			Name:                       fmt.Sprintf("Recipe %03d", i),
			Price:                      10,
			Materials:                  []models.Material{{Id: "mat-many", Quantity: 1}},
			EnableInventoryConsumption: true,
		})
	}

	_, err := env.Client.Database(env.Config.Databases[0].Database).Collection("recipes").
		InsertMany(context.Background(), docs)
	require.NoError(t, err)

	availabilities, err := svc.CheckRecipesAvailability(context.Background(), ids)
	require.NoError(t, err)
	require.Len(t, availabilities, count)
	for i, availability := range availabilities {
		assert.Equal(t, ids[i], availability.RecipeId)
	}
}

func TestRecipeService_CheckRecipesAvailability_CancelledContext(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	insertMaterial(t, env, models.Material{
		Id:      "mat-cancel",
		Name:    "Flour",
		Entries: []models.MaterialEntry{{Id: "e1", Quantity: 10}},
	})
	created, err := svc.InsertNew(models.Product{
		Name:      "Pizza",
		Price:     10,
		Materials: []models.Material{{Id: "mat-cancel", Quantity: 1}},
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = svc.CheckRecipesAvailability(ctx, []string{created.Id})
	require.Error(t, err)
}

func TestRecipeService_FillRecipeDesign(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	created, err := svc.InsertNew(models.Product{Name: "Pizza", Price: 12})
	require.NoError(t, err)

	item, err := svc.FillRecipeDesign(models.OrderItem{Product: models.Product{Id: created.Id}})
	require.NoError(t, err)
	assert.Equal(t, "Pizza", item.Product.Name)
}

func TestRecipeService_GetRecipeMaterials_Error(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	_, err := svc.GetRecipeMaterials("missing")
	assert.Error(t, err)
}

func TestRecipeService_GetProducts_ExcludeIDs(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-a", Name: "Alpha"})
	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-b", Name: "Bravo"})
	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-c", Name: "Charlie"})

	products, total, err := svc.GetProducts(GetProductsParams{
		PageNumber: 1,
		PageSize:   10,
		ExcludeIDs: []string{"p-b"},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	require.Len(t, products, 2)
	assert.ElementsMatch(t, []string{"p-a", "p-c"}, []string{products[0].Id, products[1].Id})

	// Exclusions combine with the name search. Bravo does not match the
	// search, so it only stays hidden if the search filter is applied.
	products, total, err = svc.GetProducts(GetProductsParams{
		PageNumber: 1,
		PageSize:   10,
		Search:     "ha",
		ExcludeIDs: []string{"p-a"},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, products, 1)
	assert.Equal(t, "p-c", products[0].Id)
}

func TestRecipeService_GetProducts_IncludesCategories(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-a", Name: "Alpha"})
	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-b", Name: "Bravo"})
	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-2",
		Name:     "Desserts",
		Products: []models.Product{{Id: "p-a"}, {Id: "p-b"}},
	})
	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Drinks",
		Products: []models.Product{{Id: "p-a"}, {Id: "p-missing"}},
	})
	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-3",
		Name:     "Unrelated",
		Products: []models.Product{{Id: "p-c"}},
	})

	products, _, err := svc.GetProducts(GetProductsParams{PageNumber: 1, PageSize: 10})
	require.NoError(t, err)
	require.Len(t, products, 2)

	categoriesByProduct := map[string][]string{}
	for _, product := range products {
		for _, category := range product.Categories {
			categoriesByProduct[product.Id] = append(categoriesByProduct[product.Id], category.Name)
		}
	}

	assert.Equal(t, []string{"Desserts", "Drinks"}, categoriesByProduct["p-a"])
	assert.Equal(t, []string{"Desserts"}, categoriesByProduct["p-b"])
}

func TestRecipeService_GetProducts_MalformedCategory(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-a", Name: "Alpha"})
	seedServiceDoc(t, env, "categories", map[string]interface{}{
		"id":       "c-bad",
		"name":     map[string]interface{}{"bad": true},
		"products": []interface{}{map[string]interface{}{"id": "p-a"}},
	})

	_, _, err := svc.GetProducts(GetProductsParams{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)
}

func TestRecipeService_GetRecipeTree_DanglingReferences(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	danglingMaterial, err := svc.InsertNew(models.Product{
		Name:      "Dangling Material",
		Materials: []models.Material{{Id: "missing-material", Quantity: 1}},
	})
	require.NoError(t, err)
	_, err = svc.GetRecipeTree(danglingMaterial.Id)
	assert.Error(t, err)

	danglingSubProduct, err := svc.InsertNew(models.Product{
		Name:        "Dangling SubProduct",
		SubProducts: []models.Product{{Id: "missing-subproduct"}},
	})
	require.NoError(t, err)
	_, err = svc.GetRecipeTree(danglingSubProduct.Id)
	assert.Error(t, err)
}

func TestRecipeService_FillRecipeDesign_Errors(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	_, err := svc.FillRecipeDesign(models.OrderItem{Product: models.Product{Id: "missing"}})
	assert.Error(t, err)

	parent, err := svc.InsertNew(models.Product{Name: "Pizza", Price: 12})
	require.NoError(t, err)
	_, err = svc.FillRecipeDesign(models.OrderItem{
		Product:  models.Product{Id: parent.Id},
		SubItems: []models.OrderItem{{Product: models.Product{Id: "missing-subitem"}}},
	})
	assert.Error(t, err)
}

func TestRecipeService_GetRecipeMaterials(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	created, err := svc.InsertNew(models.Product{
		Name:      "Pizza",
		Materials: []models.Material{{Id: "mat-1", Quantity: 2}},
	})
	require.NoError(t, err)

	materials, err := svc.GetRecipeMaterials(created.Id)
	require.NoError(t, err)
	require.Len(t, materials, 1)
	assert.Equal(t, "mat-1", materials[0].Id)
	assert.Equal(t, 2.0, materials[0].Quantity)
}

func TestRecipeService_CheckRecipesAvailability_EmptyList(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	availabilities, err := svc.CheckRecipesAvailability(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, availabilities)
}

func TestRecipeService_CheckRecipesAvailability_MissingReferences(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	missingMaterial, err := svc.InsertNew(models.Product{
		Name:      "Missing Material",
		Price:     1,
		Materials: []models.Material{{Id: "missing-material", Quantity: 1}},
	})
	require.NoError(t, err)
	_, err = svc.CheckRecipesAvailability(context.Background(), []string{missingMaterial.Id})
	assert.Error(t, err)

	missingSubProduct, err := svc.InsertNew(models.Product{
		Name:        "Missing SubProduct",
		Price:       1,
		SubProducts: []models.Product{{Id: "missing-subproduct"}},
	})
	require.NoError(t, err)
	_, err = svc.CheckRecipesAvailability(context.Background(), []string{missingSubProduct.Id})
	assert.Error(t, err)
}

func TestRecipeService_CheckRecipesAvailability_SubRecipes(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	insertMaterial(t, env, models.Material{
		Id:      "mat-sub",
		Name:    "Sub Flour",
		Entries: []models.MaterialEntry{{Id: "e-sub", Quantity: 4}},
	})
	insertMaterial(t, env, models.Material{
		Id:      "mat-high",
		Name:    "High Stock",
		Entries: []models.MaterialEntry{{Id: "e-high", Quantity: 100}},
	})
	insertMaterial(t, env, models.Material{
		Id:      "mat-low",
		Name:    "Low Stock",
		Entries: []models.MaterialEntry{{Id: "e-low", Quantity: 0.5}},
	})

	sub, err := svc.InsertNew(models.Product{
		Name:      "Sauce",
		Price:     2,
		Ready:     3,
		Materials: []models.Material{{Id: "mat-sub", Quantity: 2}},
	})
	require.NoError(t, err)

	parent, err := svc.InsertNew(models.Product{
		Name:  "Pizza",
		Price: 12,
		Materials: []models.Material{
			{Id: "mat-high", Quantity: 1},
			{Id: "mat-low", Quantity: 1},
		},
		SubProducts: []models.Product{{Id: sub.Id, Quantity: 5}},
	})
	require.NoError(t, err)

	availabilities, err := svc.CheckRecipesAvailability(context.Background(), []string{parent.Id})
	require.NoError(t, err)
	require.Len(t, availabilities, 1)
	assert.Equal(t, parent.Id, availabilities[0].RecipeId)
}

func TestRecipeService_MaterialAvailability_ThrottleError(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	db := env.Client.Database(env.Config.Databases[0].Database)
	_, err := svc.materialAvailability(context.Background(), "mat", db, func(ctx context.Context, fn func() error) error {
		return context.Canceled
	})
	assert.ErrorIs(t, err, context.Canceled)
}

func getCategory(t *testing.T, env *testutil.TestEnv, category_id string) models.Category {
	t.Helper()
	var category models.Category
	err := env.Client.Database(env.Config.Databases[0].Database).Collection("categories").
		FindOne(context.Background(), bson.M{"id": category_id}).Decode(&category)
	require.NoError(t, err)
	return category
}

func TestRecipeService_SetProductCategories(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Mains",
		Products: []models.Product{{Id: "p-1", Name: "Pizza"}, {Id: "p-2", Name: "Pasta"}},
	})
	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-2",
		Name:     "Drinks",
		Products: []models.Product{{Id: "p-2", Name: "Pasta"}},
	})
	seedServiceDoc(t, env, "categories", models.Category{
		Id:   "c-3",
		Name: "Desserts",
	})

	require.NoError(t, svc.SetProductCategories("p-1", "Pizza", []string{"c-2", "c-3"}))

	mains := getCategory(t, env, "c-1")
	require.Len(t, mains.Products, 1)
	assert.Equal(t, "p-2", mains.Products[0].Id)

	drinks := getCategory(t, env, "c-2")
	require.Len(t, drinks.Products, 2)
	assert.ElementsMatch(t, []string{"p-1", "p-2"}, []string{drinks.Products[0].Id, drinks.Products[1].Id})

	desserts := getCategory(t, env, "c-3")
	require.Len(t, desserts.Products, 1)
	assert.Equal(t, "p-1", desserts.Products[0].Id)

	// Re-selecting updates the stored name without duplicating the reference.
	require.NoError(t, svc.SetProductCategories("p-1", "Pizza Deluxe", []string{"c-2", "c-3"}))
	drinks = getCategory(t, env, "c-2")
	require.Len(t, drinks.Products, 2)
	for _, product := range drinks.Products {
		if product.Id == "p-1" {
			assert.Equal(t, "Pizza Deluxe", product.Name)
		}
	}

	// Empty selection removes the product from every category.
	require.NoError(t, svc.SetProductCategories("p-1", "", nil))
	for _, category_id := range []string{"c-1", "c-2", "c-3"} {
		category := getCategory(t, env, category_id)
		for _, product := range category.Products {
			assert.NotEqual(t, "p-1", product.Id)
		}
	}
}

func TestRecipeService_DeleteProduct_RemovesCategoryReferences(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	created, err := svc.InsertNew(models.Product{Name: "Pizza", Price: 10})
	require.NoError(t, err)
	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Mains",
		Products: []models.Product{{Id: created.Id, Name: "Pizza"}, {Id: "p-2", Name: "Pasta"}},
	})

	require.NoError(t, svc.DeleteProduct(created.Id))

	mains := getCategory(t, env, "c-1")
	require.Len(t, mains.Products, 1)
	assert.Equal(t, "p-2", mains.Products[0].Id)
}

func TestRecipeService_SetProductCategories_RejectsMissingCategory(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Mains",
		Products: []models.Product{{Id: "p-2", Name: "Pasta"}},
	})

	err := svc.SetProductCategories("p-1", "Pizza", []string{"c-1", "c-missing"})
	assert.Error(t, err)

	mains := getCategory(t, env, "c-1")
	require.Len(t, mains.Products, 1)
	assert.Equal(t, "p-2", mains.Products[0].Id)
}

func TestRecipeService_SetProductCategories_Concurrent(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", models.Category{
		Id:   "c-1",
		Name: "Mains",
	})

	product_ids := []string{"p-1", "p-2", "p-3"}
	errs := make([]error, len(product_ids))
	var wg sync.WaitGroup
	for index, product_id := range product_ids {
		wg.Add(1)
		go func(index int, product_id string) {
			defer wg.Done()
			errs[index] = svc.SetProductCategories(product_id, product_id, []string{"c-1"})
		}(index, product_id)
	}
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}

	mains := getCategory(t, env, "c-1")
	require.Len(t, mains.Products, len(product_ids))
	ids := make([]string, 0, len(mains.Products))
	for _, product := range mains.Products {
		ids = append(ids, product.Id)
	}
	assert.ElementsMatch(t, product_ids, ids)
}

func TestRecipeService_SetProductCategories_NoChange(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Mains",
		Products: []models.Product{{Id: "p-1", Name: "Pizza"}},
	})

	require.NoError(t, svc.SetProductCategories("p-1", "Pizza", []string{"c-1"}))

	mains := getCategory(t, env, "c-1")
	require.Len(t, mains.Products, 1)
	assert.Equal(t, "Pizza", mains.Products[0].Name)
}

func TestRecipeService_UpdateCategoryMembership_MissingCategory(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	collection := env.Client.Database(env.Config.Databases[0].Database).Collection("categories")
	err := svc.updateCategoryMembership(context.Background(), collection, "missing", "p-1", "Pizza", true)
	assert.NoError(t, err)
}

func TestRecipeService_DeleteProduct_CategoryCleanupFailure(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", map[string]interface{}{
		"id":       "c-bad",
		"name":     map[string]interface{}{"bad": true},
		"products": []interface{}{map[string]interface{}{"id": "p-1"}},
	})

	assert.Error(t, svc.DeleteProduct("p-1"))
}

func TestRecipeService_DeleteProduct_MissingRecipeCleansCategories(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Mains",
		Products: []models.Product{{Id: "p-1", Name: "Pizza"}, {Id: "p-2", Name: "Pasta"}},
	})

	require.NoError(t, svc.DeleteProduct("p-1"))

	mains := getCategory(t, env, "c-1")
	require.Len(t, mains.Products, 1)
	assert.Equal(t, "p-2", mains.Products[0].Id)
}

func TestRecipeService_ValidateCategories(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", models.Category{Id: "c-1", Name: "Mains"})

	ids, err := svc.ValidateCategories([]string{"c-1"})
	require.NoError(t, err)
	assert.Equal(t, []string{"c-1"}, ids)

	ids, err = svc.ValidateCategories([]string{"c-1", "c-1", ""})
	require.NoError(t, err)
	assert.Equal(t, []string{"c-1"}, ids)

	ids, err = svc.ValidateCategories(nil)
	require.NoError(t, err)
	assert.Empty(t, ids)

	ids, err = svc.ValidateCategories([]string{"c-missing"})
	assert.Error(t, err)
	assert.Nil(t, ids)
}

func TestRecipeService_GetProductCategoryIDs(t *testing.T) {
	env := newServiceEnv(t)
	svc := newRecipeService(env)

	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Mains",
		Products: []models.Product{{Id: "p-1"}, {Id: "p-2"}},
	})
	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-2",
		Name:     "Drinks",
		Products: []models.Product{{Id: "p-1"}},
	})

	ids, err := svc.GetProductCategoryIDs("p-1")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"c-1", "c-2"}, ids)
}
