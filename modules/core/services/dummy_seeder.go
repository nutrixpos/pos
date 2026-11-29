package services

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/nutrixpos/pos/common"
	"github.com/nutrixpos/pos/modules/core/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// dummySeedBatchSize is the maximum number of documents inserted per InsertMany
// call. Batching keeps the request size manageable for embedded FerretDB.
const dummySeedBatchSize = 200

// DummySeedOptions controls the volume of dummy data created by
// Seeder.SeedDummyData. Zero values fall back to the defaults.
type DummySeedOptions struct {
	// Products is the number of dummy products (recipes) to create.
	Products int
	// Categories is the number of dummy categories to create.
	Categories int
	// Materials is the number of dummy inventory materials to create.
	Materials int
	// RNGSeed seeds the deterministic generator so repeated runs are identical.
	RNGSeed int64
}

func (opts DummySeedOptions) withDefaults() DummySeedOptions {
	if opts.Products == 0 {
		opts.Products = 1000
	}
	if opts.Categories == 0 {
		opts.Categories = 10
	}
	if opts.Materials == 0 {
		opts.Materials = 50
	}
	return opts
}

// DummySeedResult reports how many documents were created.
type DummySeedResult struct {
	Materials  int
	Categories int
	Products   int
}

// SeedDummyData inserts dummy inventory, products and categories. It refuses to
// run when any of the target collections already contains documents, so it can
// never mix generated data with real data. Settings are bootstrapped
// idempotently (only when the settings collection is missing).
func (s *Seeder) SeedDummyData(opts DummySeedOptions) (DummySeedResult, error) {
	var result DummySeedResult

	opts = opts.withDefaults()
	if opts.Products < 1 || opts.Categories < 1 || opts.Materials < 1 {
		return result, fmt.Errorf("dummy seed requires positive products, categories and materials counts")
	}
	if len(s.Config.Databases) == 0 {
		return result, fmt.Errorf("no database configured: add a database entry to config.yaml first")
	}

	client, err := common.GetDatabaseClient(s.Logger, &s.Config)
	if err != nil {
		return result, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	db := client.Database(s.Config.Databases[0].Database)

	nonEmpty := make([]string, 0, 3)
	for _, collection := range []string{"materials", "categories", "recipes"} {
		count, err := db.Collection(collection).CountDocuments(ctx, bson.M{})
		if err != nil {
			return result, fmt.Errorf("counting %s: %w", collection, err)
		}
		if count > 0 {
			nonEmpty = append(nonEmpty, fmt.Sprintf("%s (%d)", collection, count))
		}
	}
	if len(nonEmpty) > 0 {
		return result, fmt.Errorf(
			"refusing to seed dummy data: collections already contain documents: %s; empty them first",
			strings.Join(nonEmpty, ", "),
		)
	}

	if err := s.SeedSettings(); err != nil {
		return result, err
	}

	rng := rand.New(rand.NewSource(opts.RNGSeed))

	materials := buildDummyMaterials(opts.Materials, rng)
	if err := insertDummyDocs(ctx, db.Collection("materials"), materials); err != nil {
		return result, fmt.Errorf("inserting materials: %w", err)
	}
	result.Materials = len(materials)

	products := buildDummyProducts(opts.Products, materials, rng)
	if err := insertDummyDocs(ctx, db.Collection("recipes"), products); err != nil {
		return result, fmt.Errorf("inserting products: %w", err)
	}
	result.Products = len(products)

	categories := buildDummyCategories(opts.Categories, products)
	if err := insertDummyDocs(ctx, db.Collection("categories"), categories); err != nil {
		return result, fmt.Errorf("inserting categories: %w", err)
	}
	result.Categories = len(categories)

	s.Logger.Info(fmt.Sprintf(
		"dummy seed complete: %d materials, %d categories, %d products",
		result.Materials, result.Categories, result.Products,
	))

	return result, nil
}

func buildDummyMaterials(count int, rng *rand.Rand) []models.Material {
	units := []string{"kg", "g", "litre", "ml", "piece"}
	materials := make([]models.Material, 0, count)

	for i := 0; i < count; i++ {
		entries := make([]models.MaterialEntry, 0, 2)
		entryCount := 1 + rng.Intn(2)
		for e := 0; e < entryCount; e++ {
			entries = append(entries, models.MaterialEntry{
				Id:               primitive.NewObjectID().Hex(),
				PurchaseQuantity: float64(10 + rng.Intn(90)),
				PurchasePrice:    float64(100 + rng.Intn(900)),
				Quantity:         float64(500 + rng.Intn(5000)),
				Company:          fmt.Sprintf("Demo Supplier %02d", 1+rng.Intn(10)),
				SKU:              fmt.Sprintf("MAT-%04d-%02d", i+1, e+1),
				ExpirationDate:   time.Now().AddDate(0, 6+rng.Intn(18), 0),
			})
		}

		materials = append(materials, models.Material{
			Id:      primitive.NewObjectID().Hex(),
			Name:    fmt.Sprintf("Demo Material %02d", i+1),
			Entries: entries,
			Settings: models.MaterialSettings{
				StockAlertTreshold: float64(50 + rng.Intn(200)),
			},
			Unit:    units[i%len(units)],
			Version: 1,
		})
	}

	return materials
}

func buildDummyProducts(count int, materials []models.Material, rng *rand.Rand) []models.Product {
	products := make([]models.Product, 0, count)

	for i := 0; i < count; i++ {
		componentCount := 1 + rng.Intn(3)
		if componentCount > len(materials) {
			componentCount = len(materials)
		}

		components := make([]models.Material, 0, componentCount)
		start := rng.Intn(len(materials))
		for c := 0; c < componentCount; c++ {
			material := materials[(start+c)%len(materials)]
			components = append(components, models.Material{
				Id:       material.Id,
				Name:     material.Name,
				Unit:     material.Unit,
				Quantity: float64(1+rng.Intn(5)) / 2,
			})
		}

		products = append(products, models.Product{
			Id:                         primitive.NewObjectID().Hex(),
			Name:                       fmt.Sprintf("Demo Product %04d", i+1),
			Materials:                  components,
			Price:                      float64(10 + rng.Intn(191)),
			Unit:                       "piece",
			EnableInventoryConsumption: true,
		})
	}

	return products
}

func buildDummyCategories(count int, products []models.Product) []models.Category {
	categories := make([]models.Category, count)
	references := make([][]models.Product, count)
	for i := range references {
		references[i] = []models.Product{}
	}

	for i, product := range products {
		index := i % count
		references[index] = append(references[index], models.Product{Id: product.Id})
	}

	for i := 0; i < count; i++ {
		categories[i] = models.Category{
			Id:       primitive.NewObjectID().Hex(),
			Name:     fmt.Sprintf("Demo Category %02d", i+1),
			Products: references[i],
		}
	}

	return categories
}

func insertDummyDocs[T any](ctx context.Context, collection *mongo.Collection, docs []T) error {
	for start := 0; start < len(docs); start += dummySeedBatchSize {
		end := start + dummySeedBatchSize
		if end > len(docs) {
			end = len(docs)
		}

		batch := make([]interface{}, 0, end-start)
		for i := start; i < end; i++ {
			batch = append(batch, docs[i])
		}

		if _, err := collection.InsertMany(ctx, batch); err != nil {
			return err
		}
	}

	return nil
}
