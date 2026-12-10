// Package services contains the business logic of the core module of nutrix.
//
// The services in this package are used to interact with the database and
// external services. They are used to implement the HTTP handlers in the
// handlers package.
package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nutrixpos/pos/common"
	"github.com/nutrixpos/pos/common/config"
	"github.com/nutrixpos/pos/common/logger"
	"github.com/nutrixpos/pos/modules/core/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// categoryProductsBatchSize limits the number of ids used in a single $in query
// when loading the products referenced by a page of categories.
const categoryProductsBatchSize = 500

type CategoryService struct {
	Logger logger.ILogger
	Config config.Config
}

// InsertCategory inserts a new category into the database.
func (cs *CategoryService) InsertCategory(category models.Category) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := common.GetDatabaseClient(cs.Logger, &cs.Config)
	if err != nil {
		return err
	}

	category.Id = primitive.NewObjectID().Hex()

	collection := client.Database(cs.Config.Databases[0].Database).Collection("categories")
	_, err = collection.InsertOne(ctx, category)

	return err
}

// DeleteCategory deletes a category from the database.
func (cs *CategoryService) DeleteCategory(category_id string) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := common.GetDatabaseClient(cs.Logger, &cs.Config)
	if err != nil {
		return err
	}

	collection := client.Database(cs.Config.Databases[0].Database).Collection("categories")
	_, err = collection.DeleteOne(ctx, bson.M{"id": category_id})

	return err
}

// UpdateCategory updates a category in the database.
func (cs *CategoryService) UpdateCategory(category models.Category) (updatedCategory models.Category, err error) {
	categoryWriteMu.Lock()
	defer categoryWriteMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := common.GetDatabaseClient(cs.Logger, &cs.Config)
	if err != nil {
		return updatedCategory, err
	}

	collection := client.Database(cs.Config.Databases[0].Database).Collection("categories")
	_, err = collection.UpdateOne(ctx, bson.M{"id": category.Id}, bson.M{"$set": bson.M{
		"name":     category.Name,
		"products": category.Products,
	}})

	return category, err

}

func (cs *CategoryService) GetCategories(page_number int, page_size int) (categories []models.Category, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := common.GetDatabaseClient(cs.Logger, &cs.Config)
	if err != nil {
		return categories, err
	}

	db := client.Database(cs.Config.Databases[0].Database)
	categories = make([]models.Category, 0)

	findOptions := options.Find()

	skip := (page_number - 1) * page_size
	findOptions.SetSkip(int64(skip))
	findOptions.SetLimit(int64(page_size))
	cur, err := db.Collection("categories").Find(ctx, bson.D{}, findOptions)
	if err != nil {
		return categories, err
	}
	defer func() { _ = cur.Close(ctx) }()

	for cur.Next(ctx) {
		var category models.Category
		err := cur.Decode(&category)
		if err != nil {
			return categories, err
		}

		categories = append(categories, category)
	}
	if err := cur.Err(); err != nil {
		return categories, err
	}

	// Load every referenced product in a handful of queries instead of doing a
	// FindOne per product (which was O(categories*products) and timed out on
	// larger catalogues).
	productIDs := make([]string, 0)
	seenIDs := make(map[string]struct{})
	for _, category := range categories {
		for _, product := range category.Products {
			if product.Id == "" {
				continue
			}
			if _, ok := seenIDs[product.Id]; ok {
				continue
			}
			seenIDs[product.Id] = struct{}{}
			productIDs = append(productIDs, product.Id)
		}
	}

	productsByID, err := cs.getProductsByIDs(ctx, db, productIDs)
	if err != nil {
		return categories, err
	}

	missing := make([]string, 0)
	seenMissing := make(map[string]struct{})
	for i := range categories {
		products := make([]models.Product, 0, len(categories[i].Products))
		for _, reference := range categories[i].Products {
			product, ok := productsByID[reference.Id]
			if !ok {
				if _, seen := seenMissing[reference.Id]; !seen {
					seenMissing[reference.Id] = struct{}{}
					missing = append(missing, reference.Id)
				}
				continue
			}
			products = append(products, product)
		}
		categories[i].Products = products
	}

	if len(missing) > 0 {
		const maxListed = 10
		listed := missing
		suffix := ""
		if len(listed) > maxListed {
			listed = listed[:maxListed]
			suffix = ", ..."
		}
		cs.Logger.Warning(fmt.Sprintf(
			"category lookup skipped %d missing recipe(s): %s%s",
			len(missing), strings.Join(listed, ", "), suffix,
		))
	}

	return categories, nil
}

// getProductsByIDs returns the recipes with the given ids, fetching them in
// batches to keep each query small.
func (cs *CategoryService) getProductsByIDs(ctx context.Context, db *mongo.Database, ids []string) (map[string]models.Product, error) {
	productsByID := make(map[string]models.Product, len(ids))

	for start := 0; start < len(ids); start += categoryProductsBatchSize {
		end := start + categoryProductsBatchSize
		if end > len(ids) {
			end = len(ids)
		}

		cursor, err := db.Collection("recipes").Find(ctx, bson.M{"id": bson.M{"$in": ids[start:end]}})
		if err != nil {
			return nil, err
		}

		for cursor.Next(ctx) {
			var product models.Product
			if err := cursor.Decode(&product); err != nil {
				cs.Logger.Warning(fmt.Sprintf(
					"skipping recipe in batch [%d:%d]: failed to decode: %v",
					start, end, err,
				))
				continue
			}

			productsByID[product.Id] = product
		}

		iterErr := cursor.Err()
		closeErr := cursor.Close(ctx)
		if iterErr != nil {
			return nil, iterErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}

	return productsByID, nil
}
