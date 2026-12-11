// Package handlers contains HTTP handlers for the core module of nutrix.
//
// The handlers in this package are used to handle incoming HTTP requests for
// the core module of nutrix. The handlers are used to interact with the services
// package, which contains the business logic of the core module.
//
// The handlers in this package are used to create a RESTful API for the core
// module of nutrix. The API endpoints are documented using the Swagger
// specification.
package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	"github.com/nutrixpos/pos/common/config"
	"github.com/nutrixpos/pos/common/helpers"
	"github.com/nutrixpos/pos/common/logger"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/nutrixpos/pos/modules/core/services"
)

func UpdateProductImage(config config.Config, logger logger.ILogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Parse the multipart form data
		err := r.ParseMultipartForm(32 << 20) // Max file size: 32MB
		if err != nil {
			logger.Error(fmt.Sprintf("Error parsing multipart form: %s", err.Error()))
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		params := mux.Vars(r)
		id_param := params["id"]

		product_svc := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		product, err := product_svc.GetProduct(id_param)
		if err != nil {
			logger.Error(fmt.Sprintf("Error getting product: %s", err.Error()))
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// Get the uploaded file
		file, fileHeader, err := r.FormFile("image")
		if err != nil {
			logger.Error(fmt.Sprintf("Error uploading file: %s", err.Error()))
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		names := strings.Split(fileHeader.Filename, ".")
		file_extension := ""

		if len(names) > 0 {
			file_extension = "." + names[len(names)-1]
		}

		defer func() { _ = file.Close() }()

		random_string := helpers.RandStringBytesMaskImprSrc(20)

		// Create a new file on the server
		dst, err := os.Create(helpers.ResolveOsEnvPath(config.UploadsPath) + "/" + random_string + file_extension)
		if err != nil {
			logger.Error(fmt.Sprintf("Error creating file: %s", err.Error()))
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer func() { _ = dst.Close() }()

		// Copy the uploaded file to the server file
		_, err = io.Copy(dst, file)
		if err != nil {
			logger.Error(fmt.Sprintf("Error saving file: %s", err.Error()))
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// Delete the old image file from the public directory
		oldImagePath := helpers.ResolveOsEnvPath(config.UploadsPath) + "/" + product.ImageURL

		if product.ImageURL != "" {
			err = os.Remove(oldImagePath)
			if err != nil {
				logger.Error(fmt.Sprintf("Error deleting old image file %s", err.Error()))
				// Optionally handle the error, but don't return it to the client
			}
		}

		product.ImageURL = random_string + file_extension

		if err := product_svc.UpdateProduct(id_param, product); err != nil {
			logger.Error(fmt.Sprintf("Error updating product: %s", err.Error()))
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
	}
}

// UpdateProduct returns a HTTP handler function to update a product in the database.
func UpdateProduct(config config.Config, logger logger.ILogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		params := mux.Vars(r)
		id_param := params["id"]

		request := struct {
			Data struct {
				models.Product
				CategoryIds *[]string `json:"category_ids"`
			} `json:"data"`
		}{}

		err := json.NewDecoder(r.Body).Decode(&request)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		recipeService := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		original, err := recipeService.GetProduct(id_param)
		if err != nil {
			logger.Error(err.Error())
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		original_category_ids, err := recipeService.GetProductCategoryIDs(id_param)
		if err != nil {
			logger.Error(err.Error())
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if request.Data.CategoryIds != nil {
			if _, err := recipeService.ValidateCategories(*request.Data.CategoryIds); err != nil {
				logger.Error(err.Error())
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}

		err = recipeService.UpdateProduct(id_param, request.Data.Product)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if request.Data.CategoryIds != nil {
			if err := recipeService.SetProductCategories(id_param, request.Data.Name, *request.Data.CategoryIds); err != nil {
				logger.Error(err.Error())
				if restoreErr := recipeService.SetProductCategories(id_param, original.Name, original_category_ids); restoreErr != nil {
					logger.Error("failed to restore category membership after category sync failure: " + restoreErr.Error())
				}
				if restoreErr := recipeService.UpdateProduct(id_param, original); restoreErr != nil {
					logger.Error("failed to restore product after category sync failure: " + restoreErr.Error())
				}
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}

		updated_product, err := recipeService.GetProduct(id_param)
		if err != nil {
			logger.Error(err.Error())
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		response := JSONApiOkResponse{
			Data: updated_product,
		}

		jsonResponse, err := json.Marshal(response)
		if err != nil {
			logger.Error(err.Error())
			http.Error(w, "Failed to marshal order settings response", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jsonResponse)
	}
}

// DeleteProduct returns a HTTP handler function to delete a product from the database.
func DeleteProduct(config config.Config, logger logger.ILogger) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {

		params := mux.Vars(r)
		id_param := params["id"]

		recipeService := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		product, err := recipeService.GetProduct(id_param)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if product.ImageURL != "" {
			err = os.Remove(filepath.Join(helpers.ResolveOsEnvPath(config.UploadsPath), product.ImageURL))
			if err != nil && !os.IsNotExist(err) {
				logger.Error(err.Error())
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}

		err = recipeService.DeleteProduct(id_param)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// InesrtNewProduct returns a HTTP handler function to insert a new product in the database.
func InesrtNewProduct(config config.Config, logger logger.ILogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		request := struct {
			Data models.Product `json:"data"`
		}{}

		err := json.NewDecoder(r.Body).Decode(&request)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		recipeService := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		new_product, err := recipeService.InsertNew(request.Data)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if err := recipeService.SetProductCategories(new_product.Id, new_product.Name, request.Data.CategoryIds); err != nil {
			logger.Error(err.Error())
			if cleanupErr := recipeService.DeleteProduct(new_product.Id); cleanupErr != nil {
				logger.Error("failed to roll back product after category sync failure: " + cleanupErr.Error())
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		response := JSONApiOkResponse{
			Data: new_product,
		}

		w.WriteHeader(http.StatusCreated)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

	}
}

// GetProduct gets a single product from the db
func GetProduct(config config.Config, logger logger.ILogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		params := mux.Vars(r)
		id_param := params["id"]

		recipeService := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		product, err := recipeService.GetProduct(id_param)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		response := JSONApiOkResponse{
			Data: product,
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

	}
}

// GetProducts returns a HTTP handler function to retrieve a list of products from the database.
// It requires two query string parameters:
// first_index: the index of the first product to be retrieved
// rows: the number of products to be retrieved
func GetProducts(config config.Config, logger logger.ILogger) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {

		page_number, err := strconv.Atoi(r.URL.Query().Get("page[number]"))
		if err != nil {
			page_number = 1
		}

		page_size, err := strconv.Atoi(r.URL.Query().Get("page[size]"))
		if err != nil {
			page_size = 50
		}

		search := r.URL.Query().Get("filter[search]")

		excludeIDs := make([]string, 0)
		for _, excludeID := range strings.Split(r.URL.Query().Get("filter[exclude_ids]"), ",") {
			if excludeID = strings.TrimSpace(excludeID); excludeID != "" {
				excludeIDs = append(excludeIDs, excludeID)
			}
		}

		recipeService := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		args := services.GetProductsParams{
			PageNumber: page_number,
			PageSize:   page_size,
			Search:     search,
			ExcludeIDs: excludeIDs,
		}

		products, totalRecords, err := recipeService.GetProducts(args)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		response := JSONApiOkResponse{
			Data: products,
			Meta: JSONAPIMeta{
				TotalRecords: int(totalRecords),
			},
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
}

// GetRecipeTree returns a HTTP handler function to retrieve a recipe tree.
// The recipe ID is required as query string.
func GetRecipeTree(config config.Config, logger logger.ILogger) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {

		params := mux.Vars(r)
		id_param := params["id"]

		recipeService := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		tree, err := recipeService.GetRecipeTree(id_param)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		response := JSONApiOkResponse{
			Data: tree,
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

	}
}

// GetRecipeAvailability returns a HTTP handler function to check the availability of multiple recipes.
// The recipe IDs are required as query string, comma separated.
func GetRecipeAvailability(config config.Config, logger logger.ILogger) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {

		id := r.URL.Query().Get("ids")
		if id == "" {
			http.Error(w, "recipe ids comma separated is required as query string", http.StatusBadRequest)
			return
		}

		ids := strings.Split(id, `,`)

		recipeService := services.RecipeService{
			Logger: logger,
			Config: config,
		}

		availabilities, err := recipeService.CheckRecipesAvailability(r.Context(), ids)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		response := JSONApiOkResponse{
			Data: availabilities,
		}

		jsonResponse, err := json.Marshal(response)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jsonResponse)
	}

}
