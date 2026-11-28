package handlers

import (
	"net/http"
	"testing"

	"github.com/gorilla/mux"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDisposalHandlers(t *testing.T) {
	env := newHandlerEnv(t)
	seed(t, env, "disposals", models.Disposal{Id: "d-1", Type: models.TypeDisposalMaterial, Quantity: 2, OrderId: "o-1"})

	router := mux.NewRouter()
	router.HandleFunc("/api/disposals", GetDisposals(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/disposals", InsertDisposal(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/disposals/{id}", GetDisposal(env.Config, env.Logger)).Methods(http.MethodGet)
	router.HandleFunc("/api/disposals/{id}", UpdateDisposal(env.Config, env.Logger)).Methods(http.MethodPatch)
	router.HandleFunc("/api/disposals/{id}", DeleteDisposal(env.Config, env.Logger)).Methods(http.MethodDelete)

	rec := doRequest(t, router, http.MethodGet, "/api/disposals?page[number]=1&page[size]=10", "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "d-1")

	rec = doRequest(t, router, http.MethodGet, "/api/disposals/d-1", "")
	require.Equal(t, http.StatusOK, rec.Code)

	rec = doRequest(t, router, http.MethodPatch, "/api/disposals/d-1",
		jsonBody(t, map[string]interface{}{"data": map[string]interface{}{"type": models.TypeDisposalMaterial, "material_id": "m-1"}}))
	require.Equal(t, http.StatusOK, rec.Code)

	rec = doRequest(t, router, http.MethodDelete, "/api/disposals/d-1", "")
	require.Equal(t, http.StatusNoContent, rec.Code)

	rec = doRequest(t, router, http.MethodGet, "/api/disposals/missing", "")
	assert.Equal(t, http.StatusInternalServerError, rec.Code)

	// Material disposal is decoded from the raw JSON body.
	rec = doRequest(t, router, http.MethodPost, "/api/disposals",
		jsonBody(t, map[string]interface{}{"data": map[string]interface{}{
			"type":        models.TypeDisposalMaterial,
			"order_id":    "o-2",
			"quantity":    1,
			"material_id": "m-1",
			"entry_id":    "e-1",
		}}))
	require.Equal(t, http.StatusCreated, rec.Code)

	// Product disposal is decoded from the raw JSON body.
	rec = doRequest(t, router, http.MethodPost, "/api/disposals",
		jsonBody(t, map[string]interface{}{"data": map[string]interface{}{
			"type":     models.TypeDisposalProduct,
			"order_id": "o-3",
			"quantity": 1,
			"item":     models.OrderItem{Id: "i-2"},
		}}))
	require.Equal(t, http.StatusCreated, rec.Code)

	// Unknown disposal types are rejected.
	rec = doRequest(t, router, http.MethodPost, "/api/disposals",
		jsonBody(t, map[string]interface{}{"data": map[string]interface{}{"id": "d-2", "type": "unknown"}}))
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// A data value that is not a JSON object cannot be decoded.
	rec = doRequest(t, router, http.MethodPost, "/api/disposals",
		jsonBody(t, map[string]interface{}{"data": "not-an-object"}))
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// A malformed envelope is rejected.
	rec = doRequest(t, router, http.MethodPost, "/api/disposals", "{")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Matching types with wrongly typed fields are rejected.
	rec = doRequest(t, router, http.MethodPost, "/api/disposals",
		jsonBody(t, map[string]interface{}{"data": map[string]interface{}{
			"type": models.TypeDisposalMaterial, "quantity": "oops",
		}}))
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = doRequest(t, router, http.MethodPost, "/api/disposals",
		jsonBody(t, map[string]interface{}{"data": map[string]interface{}{
			"type": models.TypeDisposalProduct, "quantity": "oops",
		}}))
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Listing without pagination falls back to the defaults.
	rec = doRequest(t, router, http.MethodGet, "/api/disposals", "")
	require.Equal(t, http.StatusOK, rec.Code)

	rec = doRequest(t, router, http.MethodPatch, "/api/disposals/d-1", "{")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
