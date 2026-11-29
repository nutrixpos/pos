package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/nutrixpos/pos/internal/testutil"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

type recordingLogger struct {
	errors   []string
	warnings []string
}

func (l *recordingLogger) Info(string, ...interface{}) {}

func (l *recordingLogger) Warning(message string, _ ...interface{}) {
	l.warnings = append(l.warnings, message)
}

func (l *recordingLogger) Error(message string, _ ...interface{}) {
	l.errors = append(l.errors, message)
}

func insertTestDocs(t *testing.T, env *testutil.TestEnv, collection string, docs []interface{}) {
	t.Helper()
	const batchSize = 200
	coll := env.Client.Database(env.Config.Databases[0].Database).Collection(collection)

	for start := 0; start < len(docs); start += batchSize {
		end := start + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		_, err := coll.InsertMany(context.Background(), docs[start:end])
		require.NoError(t, err)
	}
}

func TestCategoryService_GetCategories_LoadsProducts(t *testing.T) {
	env := newServiceEnv(t)
	svc := CategoryService{Logger: env.Logger, Config: env.Config}

	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-1", Name: "Pizza", Price: 10})
	seedServiceDoc(t, env, "recipes", models.Product{Id: "p-2", Name: "Pasta", Price: 12})
	seedServiceDoc(t, env, "categories", models.Category{
		Id:       "c-1",
		Name:     "Mains",
		Products: []models.Product{{Id: "p-1"}, {Id: "p-2"}},
	})

	categories, err := svc.GetCategories(1, 10)
	require.NoError(t, err)
	require.Len(t, categories, 1)
	require.Len(t, categories[0].Products, 2)
	assert.Equal(t, "Pizza", categories[0].Products[0].Name)
	assert.Equal(t, "Pasta", categories[0].Products[1].Name)
}

func TestCategoryService_getProductsByIDs_SkipsUndecodableRecipes(t *testing.T) {
	env := newServiceEnv(t)
	db := env.Client.Database(env.Config.Databases[0].Database)

	seedServiceDoc(t, env, "recipes", models.Product{Id: "good-1", Name: "Pizza", Price: 10})
	seedServiceDoc(t, env, "recipes", bson.M{"id": "bad-1", "name": "Broken", "price": "not-a-number"})

	log := &recordingLogger{}
	svc := CategoryService{Logger: log, Config: env.Config}

	got, err := svc.getProductsByIDs(context.Background(), db, []string{"good-1", "bad-1"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Contains(t, got, "good-1")
	require.Len(t, log.warnings, 1)
	assert.Contains(t, log.warnings[0], "failed to decode")
}

func TestCategoryService_GetCategories_LargeCatalogue(t *testing.T) {
	env := newServiceEnv(t)

	const productCount = 600
	const categoryCount = 3

	products := make([]interface{}, 0, productCount)
	for i := 0; i < productCount; i++ {
		products = append(products, models.Product{
			Id:    fmt.Sprintf("p-%04d", i),
			Name:  fmt.Sprintf("Product %04d", i),
			Price: 10,
		})
	}
	insertTestDocs(t, env, "recipes", products)

	categories := make([]interface{}, 0, categoryCount)
	for c := 0; c < categoryCount; c++ {
		references := make([]models.Product, 0, productCount/categoryCount+1)
		for i := c; i < productCount; i += categoryCount {
			references = append(references, models.Product{Id: fmt.Sprintf("p-%04d", i)})
		}
		// One dangling reference per category must be filtered out.
		references = append(references, models.Product{Id: fmt.Sprintf("missing-%d", c)})

		categories = append(categories, models.Category{
			Id:       fmt.Sprintf("c-%d", c),
			Name:     fmt.Sprintf("Category %d", c),
			Products: references,
		})
	}
	insertTestDocs(t, env, "categories", categories)

	log := &recordingLogger{}
	svc := CategoryService{Logger: log, Config: env.Config}

	got, err := svc.GetCategories(1, 10)
	require.NoError(t, err)
	require.Len(t, got, categoryCount)

	total := 0
	for _, category := range got {
		total += len(category.Products)
		for _, product := range category.Products {
			assert.NotEmpty(t, product.Name)
			assert.NotEmpty(t, product.Id)
		}
	}
	assert.Equal(t, productCount, total)
	assert.Empty(t, log.errors)
	require.Len(t, log.warnings, 1)
	assert.Contains(t, log.warnings[0], "missing recipe")
}
