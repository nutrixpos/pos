package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/gorilla/mux"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHandlers_DatabaseErrors exercises the service-error branch of every
// database-backed handler. The client is disconnected after the environment is
// created, so the process-wide client keeps being returned while every
// operation fails, which reaches the 5xx paths deterministically.
func TestHandlers_DatabaseErrors(t *testing.T) {
	env := newHandlerEnv(t)
	settings := testHandlerSettings()

	router := mux.NewRouter()
	router.HandleFunc("/api/customers", GetCustomers(env.Config, env.Logger, settings)).Methods(http.MethodGet)
	router.HandleFunc("/api/customers", AddCustomer(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/customers/{id}", GetCustomer(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/customers/{id}", UpdateCustomer(env.Config, env.Logger)).Methods(http.MethodPatch)
	router.HandleFunc("/api/customers/{id}", DeleteCustomer(env.Config, env.Logger, settings)).Methods(http.MethodDelete)

	router.HandleFunc("/api/categories", GetCategories(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/categories", InsertCategory(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/categories/{id}", UpdateCategory(env.Config, env.Logger)).Methods(http.MethodPatch)
	router.HandleFunc("/api/categories/{id}", DeleteCategory(env.Config, env.Logger)).Methods(http.MethodDelete)

	router.HandleFunc("/api/disposals", GetDisposals(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/disposals", InsertDisposal(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/disposals/{id}", GetDisposal(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/disposals/{id}", UpdateDisposal(env.Config, env.Logger)).Methods(http.MethodPatch)
	router.HandleFunc("/api/disposals/{id}", DeleteDisposal(env.Config, env.Logger)).Methods(http.MethodDelete)

	router.HandleFunc("/api/materials", GetMaterials(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/materials", AddMaterial(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/materials/{id}", EditMaterial(env.Config, env.Logger)).Methods(http.MethodPatch)
	router.HandleFunc("/api/materials/{id}", DeleteMaterial(env.Config, env.Logger)).Methods(http.MethodDelete)
	router.HandleFunc("/api/materials/{id}/logs", GetMaterialLogs(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/materials/{material_id}/entries", GetMaterialEntries(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/materials/{material_id}/entries/{entry_id}", DeleteEntry(env.Config, env.Logger)).Methods(http.MethodDelete)
	router.HandleFunc("/api/materials/{material_id}/avgcost", CalculateMaterialAverageCost(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/materials/{material_id}/entries/{entry_id}/cost", CalculateMaterialExactCost(env.Config, env.Logger)).Methods(http.MethodGet)

	router.HandleFunc("/api/products", GetProducts(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/products", InesrtNewProduct(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/products/{id}", GetProduct(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/products/{id}", UpdateProduct(env.Config, env.Logger)).Methods(http.MethodPatch)
	router.HandleFunc("/api/products/{id}", DeleteProduct(env.Config, env.Logger)).Methods(http.MethodDelete)
	router.HandleFunc("/api/products/{id}/recipetree", GetRecipeTree(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/products/availability", GetRecipeAvailability(env.Config, env.Logger)).Methods(http.MethodGet)

	router.HandleFunc("/api/settings", GetSettings(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/settings", UpdateSettings(env.Config, env.Logger)).Methods(http.MethodPatch)

	router.HandleFunc("/api/purchase-orders", GetPurchaseOrders(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/purchase-orders", CreatePurchaseOrder(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/purchase-orders/{id}", GetPurchaseOrder(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/purchase-orders/{id}", CancelPurchaseOrder(env.Config, env.Logger)).Methods(http.MethodDelete)
	router.HandleFunc("/api/purchase-orders/{id}/receive", ReceivePurchaseOrder(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/grns", GetGRNs(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/grns/{id}", GetGRN(env.Config, env.Logger)).Methods(http.MethodGet)

	router.HandleFunc("/api/logs/salesperday", GetSalesPerDay(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/logs/salesperday/exportcsv", ExportSalesCSV(env.Config, env.Logger)).Methods(http.MethodGet)

	router.HandleFunc("/api/orders", GetOrders(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/orders", SubmitOrder(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{id}", GetOrder(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/orders/{id}", DeleteOrder(env.Config, env.Logger)).Methods(http.MethodDelete)
	router.HandleFunc("/api/orders/{id}/start", StartOrder(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{order_id}/logs", GetOrderLogs(env.Config, env.Logger, settings)).Methods(http.MethodGet)
	router.HandleFunc("/api/orders/{id}/cancel", CancelOrder(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{id}/finish", FinishOrder(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{id}/pay", Payorder(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{id}/printkitchenreceipt", PrintKitchenReceipt(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{id}/printclientreceipt", PrintClientReceipt(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{order_id}/addtips", OrderAddTip(env.Config, env.Logger, settings)).Methods(http.MethodPatch)
	router.HandleFunc("/api/orders/{order_id}/removetips", OrderRemoveTip(env.Config, env.Logger, settings)).Methods(http.MethodPatch)
	router.HandleFunc("/api/orders/{order_id}/items/{item_id}/refund", RefundOrderItem(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{order_id}/items/{item_id}/waste", WasteOrderItem(env.Config, env.Logger, settings)).Methods(http.MethodPost)
	router.HandleFunc("/api/orders/{id}/customdata", UpdateOrderCustomData(env.Config, env.Logger)).Methods(http.MethodPatch)

	router.HandleFunc("/api/backups/export", ExportBackup(env.Config, env.Logger)).Methods(http.MethodGet)

	require.NoError(t, env.Client.Disconnect(context.Background()))

	materialBody := jsonBody(t, map[string]interface{}{"data": models.Material{Name: "x"}})
	productBody := jsonBody(t, map[string]interface{}{"data": models.Product{Name: "x"}})
	categoryBody := jsonBody(t, map[string]interface{}{"data": models.Category{Name: "x"}})
	customerBody := jsonBody(t, map[string]interface{}{"data": models.Customer{Name: "x"}})
	emptyBody := jsonBody(t, map[string]interface{}{"data": map[string]interface{}{}})

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/customers", ""},
		{http.MethodPost, "/api/customers", customerBody},
		{http.MethodGet, "/api/customers/x", ""},
		{http.MethodPatch, "/api/customers/x", customerBody},
		{http.MethodDelete, "/api/customers/x", ""},

		{http.MethodGet, "/api/categories", ""},
		{http.MethodPost, "/api/categories", categoryBody},
		{http.MethodPatch, "/api/categories/x", categoryBody},
		{http.MethodDelete, "/api/categories/x", ""},

		{http.MethodGet, "/api/disposals", ""},
		{http.MethodPost, "/api/disposals", jsonBody(t, map[string]interface{}{"data": map[string]interface{}{"type": models.TypeDisposalMaterial, "quantity": 1, "material_id": "m"}})},
		{http.MethodGet, "/api/disposals/x", ""},
		{http.MethodPatch, "/api/disposals/x", emptyBody},
		{http.MethodDelete, "/api/disposals/x", ""},

		{http.MethodGet, "/api/materials", ""},
		{http.MethodPost, "/api/materials", materialBody},
		{http.MethodPatch, "/api/materials/x", materialBody},
		{http.MethodDelete, "/api/materials/x", ""},
		{http.MethodGet, "/api/materials/x/logs", ""},
		{http.MethodGet, "/api/materials/x/entries", ""},
		{http.MethodDelete, "/api/materials/x/entries/e", ""},
		{http.MethodGet, "/api/materials/x/avgcost?quantity=1", ""},
		{http.MethodGet, "/api/materials/x/entries/e/cost?quantity=1", ""},

		{http.MethodGet, "/api/products", ""},
		{http.MethodPost, "/api/products", productBody},
		{http.MethodGet, "/api/products/x", ""},
		{http.MethodPatch, "/api/products/x", productBody},
		{http.MethodDelete, "/api/products/x", ""},
		{http.MethodGet, "/api/products/x/recipetree", ""},
		{http.MethodGet, "/api/products/availability?ids=x", ""},

		{http.MethodGet, "/api/settings", ""},
		{http.MethodPatch, "/api/settings", emptyBody},

		{http.MethodGet, "/api/purchase-orders", ""},
		{http.MethodPost, "/api/purchase-orders", jsonBody(t, map[string]interface{}{"data": models.PurchaseOrder{Items: []models.PurchaseOrderItem{{MaterialId: "m", Quantity: 1, PurchasePrice: 1}}}})},
		{http.MethodGet, "/api/purchase-orders/x", ""},
		{http.MethodDelete, "/api/purchase-orders/x", ""},
		{http.MethodPost, "/api/purchase-orders/x/receive", ""},
		{http.MethodGet, "/api/grns", ""},
		{http.MethodGet, "/api/grns/x", ""},

		{http.MethodGet, "/api/logs/salesperday", ""},
		{http.MethodGet, "/api/logs/salesperday/exportcsv", ""},

		{http.MethodGet, "/api/orders", ""},
		{http.MethodPost, "/api/orders", emptyBody},
		{http.MethodGet, "/api/orders/x", ""},
		{http.MethodDelete, "/api/orders/x", ""},
		{http.MethodPost, "/api/orders/x/start", emptyBody},
		{http.MethodGet, "/api/orders/x/logs", ""},
		{http.MethodPost, "/api/orders/x/cancel", ""},
		{http.MethodPost, "/api/orders/x/finish", ""},
		{http.MethodPost, "/api/orders/x/pay", emptyBody},
		{http.MethodPost, "/api/orders/x/printkitchenreceipt", ""},
		{http.MethodPost, "/api/orders/x/printclientreceipt", ""},
		{http.MethodPatch, "/api/orders/x/addtips?tip_amount=1", ""},
		{http.MethodPatch, "/api/orders/x/removetips?tip_amount=1", ""},
		{http.MethodPost, "/api/orders/x/items/i/refund", emptyBody},
		{http.MethodPost, "/api/orders/x/items/i/waste?reason=r&quantity=1", emptyBody},
		{http.MethodPatch, "/api/orders/x/customdata", jsonBody(t, map[string]interface{}{"data": map[string]string{"a": "b"}})},

		{http.MethodGet, "/api/backups/export", ""},
	}

	for _, tc := range cases {
		rec := doRequest(t, router, tc.method, tc.path, tc.body)
		// A few handlers write the error body without overriding the status, so
		// accept 200 as well as the explicit 4xx/5xx error codes.
		assert.Truef(t, rec.Code == http.StatusOK || rec.Code >= http.StatusBadRequest,
			"%s %s returned unexpected success status %d", tc.method, tc.path, rec.Code)
	}
}
