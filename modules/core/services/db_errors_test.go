package services

import (
	"context"
	"testing"

	"github.com/nutrixpos/pos/internal/testutil"
	"github.com/nutrixpos/pos/modules/core/dto"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// disconnectDatabase simulates a database outage so that the error handling of
// the services can be exercised deterministically. The process-wide client
// stays non-nil, so GetDatabaseClient keeps returning it while every operation
// fails with ErrClientDisconnected.
func disconnectDatabase(t *testing.T, env *testutil.TestEnv) {
	t.Helper()
	require.NoError(t, env.Client.Disconnect(context.Background()))
}

func TestCustomersService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := CustomersService{Logger: env.Logger, Config: env.Config}

	_, _, err := svc.GetCustomers(GetCustomersParams{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)

	_, err = svc.GetCustomer("x")
	assert.Error(t, err)

	_, err = svc.InsertNew(models.Customer{Name: "x"})
	assert.Error(t, err)

	_, err = svc.UpdateCustomer(models.Customer{Name: "x"}, "x")
	assert.Error(t, err)

	assert.Error(t, svc.DeleteCustomer("x"))
}

func TestCategoryService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := CategoryService{Logger: env.Logger, Config: env.Config}

	assert.Error(t, svc.InsertCategory(models.Category{Name: "x"}))
	assert.Error(t, svc.DeleteCategory("x"))

	_, err := svc.UpdateCategory(models.Category{Id: "x", Name: "x"})
	assert.Error(t, err)

	_, err = svc.GetCategories(1, 10)
	assert.Error(t, err)
}

func TestDisposalService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := DisposalService{Logger: env.Logger, Config: env.Config}

	_, err := svc.GetDisposal("x")
	assert.Error(t, err)

	_, _, err = svc.GetDisposals(GetDisposalsParameters{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)

	assert.Error(t, svc.DeleteDisposal("x"))
	assert.Error(t, svc.AddMaterialDisposal(models.MaterialDisposal{}, "u"))
	assert.Error(t, svc.AddProductDisposal(models.ProductDisposal{}, "u"))
}

func TestSettingsService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := SettingsService{Config: env.Config, Logger: env.Logger}

	assert.Error(t, svc.UpdateSettings(models.Settings{}))

	_, err := svc.GetSettings()
	assert.Error(t, err)
}

func TestLogService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := LogService{Logger: env.Logger, Config: env.Config}

	_, _, err := svc.GetMaterialLogs("m", 1, 10)
	assert.Error(t, err)

	assert.Nil(t, svc.GetSalesLogs())

	_, err = svc.GetOrderItemsRefundLogs([][]string{{"o"}})
	assert.Error(t, err)
}

func TestMaterialsService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := MaterialService{Logger: env.Logger, Config: env.Config}

	_, _, err := svc.GetMaterialEntries("m", GetMaterialEntriesParams{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)

	_, err = svc.GetMaterial("m")
	assert.Error(t, err)

	assert.Error(t, svc.Waste("e", "m", 1, "o", "r", false, "u"))
	assert.Error(t, svc.InventoryReturn("e", "m", 1, "o", "r", false, "u"))

	_, err = svc.CalculateMaterialAverageCost("m", 1)
	assert.Error(t, err)

	_, err = svc.CalculateMaterialExactCost("e", "m", 1)
	assert.Error(t, err)

	_, err = svc.GetMaterialEntryAvailability("m", "e")
	assert.Error(t, err)

	_, err = svc.GetComponentAvailability("m")
	assert.Error(t, err)

	_, err = svc.GetMaterials(1, 10)
	assert.Error(t, err)

	assert.Error(t, svc.DeleteMaterial("m"))
	assert.Error(t, svc.EditMaterial("m", models.Material{Id: "m"}))
	assert.Error(t, svc.AddComponent(models.Material{Id: "m"}, "u"))
	assert.Error(t, svc.DeleteEntry("e", "m"))
}

func TestProductsService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := RecipeService{Logger: env.Logger, Config: env.Config}

	assert.Error(t, svc.Waste("p", 1, "o", "r", false, models.OrderItem{}, "u"))
	assert.Error(t, svc.Waste("p", 1, "o", "r", true, models.OrderItem{}, "u"))
	assert.Error(t, svc.Increase("p", 1, "s", "o", "u"))

	_, err := svc.GetProduct("p")
	assert.Error(t, err)

	assert.Error(t, svc.UpdateProduct("p", models.Product{Id: "p"}))
	assert.Error(t, svc.DeleteProduct("p"))

	_, err = svc.InsertNew(models.Product{Name: "p"})
	assert.Error(t, err)

	_, _, err = svc.GetProducts(GetProductsParams{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)

	assert.Error(t, svc.ConsumeFromReady("p", 1))

	_, err = svc.GetRecipeMaterials("p")
	assert.Error(t, err)

	_, err = svc.GetRecipeTree("p")
	assert.Error(t, err)

	_, err = svc.GetReadyNumber("p")
	assert.Error(t, err)

	_, err = svc.CheckRecipesAvailability(context.Background(), []string{"p"})
	assert.Error(t, err)

	db := env.Client.Database(env.Config.Databases[0].Database)
	assert.Error(t, svc.attachProductCategories(context.Background(), db, []models.Product{{Id: "p"}}))
}

func TestSalesService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := SalesService{Logger: env.Logger, Config: env.Config}

	_, _, err := svc.GetSalesPerday(1, 10)
	assert.Error(t, err)

	assert.Error(t, svc.SetOrderToSalesDay(models.Order{Id: "o"}))

	assert.Error(t, svc.AddOrderToSalesDay(models.Order{Id: "o"}, []models.ItemCost{}, "u"))
}

func TestPurchaseOrderService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := PurchaseOrderService{Logger: env.Logger, Config: env.Config}

	_, err := svc.CreatePurchaseOrder(models.PurchaseOrder{
		Items: []models.PurchaseOrderItem{{MaterialId: "m", Quantity: 1, PurchasePrice: 1}},
	}, "u")
	assert.Error(t, err)

	_, _, err = svc.GetPurchaseOrders(GetPurchaseOrdersParams{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)

	_, err = svc.GetPurchaseOrder("po")
	assert.Error(t, err)

	assert.Error(t, svc.CancelPurchaseOrder("po"))

	_, err = svc.ReceivePurchaseOrder("po", "u", nil)
	assert.Error(t, err)

	_, _, err = svc.GetGRNs(GetGRNsParams{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)

	_, err = svc.GetGRN("grn")
	assert.Error(t, err)
}

func TestOrderService_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := OrderService{Logger: env.Logger, Config: env.Config}

	assert.Error(t, svc.RemoveTip("o", 1))
	assert.Error(t, svc.AddTip("o", 1))

	_, err := svc.GetLogs("o")
	assert.Error(t, err)

	assert.Error(t, svc.WasteOrderItem(models.OrderItem{}, "o", 1, "r", nil, "u"))
	assert.Error(t, svc.RefundItem(dto.OrderItemRefundRequest{OrderId: "o"}, "u"))
	assert.Error(t, svc.DeleteOrder("o"))
	assert.Error(t, svc.PayUnpaidOrder("o", nil))

	_, err = svc.GetUnpaidOrders()
	assert.Error(t, err)

	assert.Error(t, svc.CancelOrder("o"))

	assert.Error(t, svc.FinishOrder("o", "u"))

	_, err = svc.GetOrderDisplayId()
	assert.Error(t, err)

	_, err = svc.SubmitOrder(models.Order{Id: "o", Items: []models.OrderItem{}})
	assert.Error(t, err)

	_, _, err = svc.GetOrders(GetOrdersParameters{PageNumber: 1, PageSize: 10})
	assert.Error(t, err)

	assert.Error(t, svc.StartOrder("o", nil, "u"))
	assert.Error(t, svc.UpdateCustomData("o", map[string]string{"a": "b"}))

	_, err = svc.GetOrder("o")
	assert.Error(t, err)
}

func TestBackground_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	env.Config.Databases[0].Name = env.Config.Databases[0].Database
	disconnectDatabase(t, env)

	notifier := &fakeNotification{}
	CheckExpirationDates(env.Logger, env.Config, notifier)
	assert.Empty(t, notifier.topics)
}

func TestSeeder_DatabaseErrors(t *testing.T) {
	env := newServiceEnv(t)
	disconnectDatabase(t, env)

	svc := Seeder{Logger: env.Logger, Config: env.Config}

	assert.Error(t, svc.SeedSettings())
	assert.Error(t, svc.SeedProducts())
	assert.Error(t, svc.SeedCategories())
	assert.Error(t, svc.SeedMaterials(false))
}
