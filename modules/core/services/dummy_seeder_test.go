package services

import (
	"context"
	"testing"

	authmw "github.com/nutrixpos/pos/modules/auth/middlewares"
	authmodels "github.com/nutrixpos/pos/modules/auth/models"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

func TestSeeder_SeedDummyData(t *testing.T) {
	env := newServiceEnv(t)
	svc := Seeder{Logger: env.Logger, Config: env.Config}

	result, err := svc.SeedDummyData(DummySeedOptions{
		Products:   25,
		Categories: 3,
		Materials:  5,
		Users:      3,
		Customers:  7,
		RNGSeed:    42,
	})
	require.NoError(t, err)
	assert.Equal(t, 25, result.Products)
	assert.Equal(t, 3, result.Categories)
	assert.Equal(t, 5, result.Materials)
	assert.Equal(t, 3, result.Users)
	assert.Equal(t, 7, result.Customers)

	db := env.Client.Database(env.Config.Databases[0].Database)
	ctx := context.Background()

	for collection, want := range map[string]int64{
		"materials":  5,
		"categories": 3,
		"recipes":    25,
		"users":      3,
		"customers":  7,
	} {
		got, err := db.Collection(collection).CountDocuments(ctx, bson.M{})
		require.NoError(t, err)
		assert.Equal(t, want, got, collection)
	}

	// Every generated product references materials that actually exist.
	cursor, err := db.Collection("recipes").Find(ctx, bson.M{})
	require.NoError(t, err)
	var products []models.Product
	require.NoError(t, cursor.All(ctx, &products))
	require.Len(t, products, 25)
	for _, product := range products {
		assert.NotEmpty(t, product.Materials)
		for _, component := range product.Materials {
			count, err := db.Collection("materials").CountDocuments(ctx, bson.M{"id": component.Id})
			require.NoError(t, err)
			assert.Equal(t, int64(1), count, "product %s references missing material %s", product.Name, component.Id)
		}
	}

	// Categories reference existing products and cover all of them.
	var categories []models.Category
	cursor, err = db.Collection("categories").Find(ctx, bson.M{})
	require.NoError(t, err)
	require.NoError(t, cursor.All(ctx, &categories))
	require.Len(t, categories, 3)

	referenced := map[string]bool{}
	for _, category := range categories {
		for _, product := range category.Products {
			count, err := db.Collection("recipes").CountDocuments(ctx, bson.M{"id": product.Id})
			require.NoError(t, err)
			assert.Equal(t, int64(1), count, "category %s references missing product %s", category.Name, product.Id)
			referenced[product.Id] = true
		}
	}
	assert.Len(t, referenced, 25)

	var admin authmodels.User
	require.NoError(t, db.Collection("users").FindOne(ctx, bson.M{"username": "admin"}).Decode(&admin))
	assert.Equal(t, []string{"superuser"}, admin.Roles)
	assert.True(t, authmw.CheckPassword("admin123", admin.PasswordHash))
	assert.Equal(t, "admin@example.com", admin.Email)

	var cashier authmodels.User
	require.NoError(t, db.Collection("users").FindOne(ctx, bson.M{"username": "cashier"}).Decode(&cashier))
	assert.Equal(t, []string{"cashier"}, cashier.Roles)
	assert.True(t, authmw.CheckPassword("cashier123", cashier.PasswordHash))

	var generated authmodels.User
	require.NoError(t, db.Collection("users").FindOne(ctx, bson.M{"username": "user003"}).Decode(&generated))
	assert.True(t, authmw.CheckPassword("demo1234", generated.PasswordHash))
}

func TestSeeder_SeedDummyData_SkipsExistingMaterials(t *testing.T) {
	env := newServiceEnv(t)
	seedServiceDoc(t, env, "materials", models.Material{Id: "existing", Name: "Existing"})

	svc := Seeder{Logger: env.Logger, Config: env.Config}
	result, err := svc.SeedDummyData(DummySeedOptions{
		Products:   5,
		Categories: 1,
		Materials:  2,
		Users:      2,
		Customers:  3,
		RNGSeed:    1,
	})
	require.NoError(t, err)
	assert.Zero(t, result.Materials)
	assert.Equal(t, 5, result.Products)
	assert.Equal(t, 1, result.Categories)
	assert.Equal(t, 2, result.Users)
	assert.Equal(t, 3, result.Customers)

	db := env.Client.Database(env.Config.Databases[0].Database)
	ctx := context.Background()

	count, err := db.Collection("materials").CountDocuments(ctx, bson.M{})
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "existing material must be untouched")

	// Products reference the existing material without modifying the collection.
	var product models.Product
	require.NoError(t, db.Collection("recipes").FindOne(ctx, bson.M{}).Decode(&product))
	require.NotEmpty(t, product.Materials)
	assert.Equal(t, "existing", product.Materials[0].Id)

	for collection, want := range map[string]int64{
		"recipes":    5,
		"categories": 1,
		"users":      2,
		"customers":  3,
	} {
		count, err := db.Collection(collection).CountDocuments(ctx, bson.M{})
		require.NoError(t, err)
		assert.Equal(t, want, count, collection)
	}
}

func TestSeeder_SeedDummyData_SkipsExistingUsersAndCustomers(t *testing.T) {
	for _, collection := range []string{"users", "customers"} {
		t.Run(collection, func(t *testing.T) {
			env := newServiceEnv(t)
			var doc interface{}
			if collection == "users" {
				doc = authmodels.User{Username: "existing"}
			} else {
				doc = models.Customer{Id: "existing", Name: "Existing"}
			}
			seedServiceDoc(t, env, collection, doc)

			svc := Seeder{Logger: env.Logger, Config: env.Config}
			result, err := svc.SeedDummyData(DummySeedOptions{
				Products:   5,
				Categories: 1,
				Materials:  2,
				Users:      2,
				Customers:  3,
				RNGSeed:    1,
			})
			require.NoError(t, err)

			db := env.Client.Database(env.Config.Databases[0].Database)
			ctx := context.Background()

			count, err := db.Collection(collection).CountDocuments(ctx, bson.M{})
			require.NoError(t, err)
			assert.Equal(t, int64(1), count, "existing document must be untouched")

			if collection == "users" {
				assert.Zero(t, result.Users)
				assert.Equal(t, 3, result.Customers)
			} else {
				assert.Equal(t, 2, result.Users)
				assert.Zero(t, result.Customers)
			}

			for other, want := range map[string]int{
				"materials":  2,
				"recipes":    5,
				"categories": 1,
			} {
				n, err := db.Collection(other).CountDocuments(ctx, bson.M{})
				require.NoError(t, err)
				assert.Equal(t, int64(want), n, other)
			}
		})
	}
}

func TestSeeder_SeedDummyData_CustomersIndependentOfOtherCollections(t *testing.T) {
	env := newServiceEnv(t)
	seedServiceDoc(t, env, "materials", models.Material{Id: "existing-material", Name: "Existing"})
	seedServiceDoc(t, env, "recipes", models.Product{Id: "existing-product", Name: "Existing"})
	seedServiceDoc(t, env, "categories", models.Category{Id: "existing-category", Name: "Existing"})
	seedServiceDoc(t, env, "users", authmodels.User{Username: "existing"})

	svc := Seeder{Logger: env.Logger, Config: env.Config}
	result, err := svc.SeedDummyData(DummySeedOptions{
		Products:   5,
		Categories: 1,
		Materials:  2,
		Users:      2,
		Customers:  4,
		RNGSeed:    1,
	})
	require.NoError(t, err)
	assert.Zero(t, result.Materials)
	assert.Zero(t, result.Products)
	assert.Zero(t, result.Categories)
	assert.Zero(t, result.Users)
	assert.Equal(t, 4, result.Customers)

	db := env.Client.Database(env.Config.Databases[0].Database)
	ctx := context.Background()

	for collection, want := range map[string]int64{
		"materials":  1,
		"recipes":    1,
		"categories": 1,
		"users":      1,
		"customers":  4,
	} {
		count, err := db.Collection(collection).CountDocuments(ctx, bson.M{})
		require.NoError(t, err)
		assert.Equal(t, want, count, collection)
	}
}

func TestSeeder_SeedDummyData_NoDatabase(t *testing.T) {
	svc := Seeder{}
	_, err := svc.SeedDummyData(DummySeedOptions{Products: 1, Categories: 1, Materials: 1, Users: 1, Customers: 1})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no database configured")
}

func TestSeeder_SeedDummyData_InvalidCounts(t *testing.T) {
	svc := Seeder{}
	_, err := svc.SeedDummyData(DummySeedOptions{Products: -1, Categories: 1, Materials: 1, Users: 1, Customers: 1})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "positive")
}

func TestDummySeedOptions_Defaults(t *testing.T) {
	opts := DummySeedOptions{}.withDefaults()
	assert.Equal(t, 1000, opts.Products)
	assert.Equal(t, 10, opts.Categories)
	assert.Equal(t, 50, opts.Materials)
	assert.Equal(t, 2, opts.Users)
	assert.Equal(t, 20, opts.Customers)
}
