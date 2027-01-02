package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorilla/mux"
	"github.com/nutrixpos/pos/common/config"
	"github.com/nutrixpos/pos/internal/testutil"
	"github.com/nutrixpos/pos/modules/auth/middlewares"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/nutrixpos/pos/modules/core/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func seedBackupHandlerData(t *testing.T, env *testutil.TestEnv, uploads string) {
	t.Helper()

	seed(t, env, "materials", models.Material{
		Id:      "mat-1",
		Name:    "Flour",
		Entries: []models.MaterialEntry{{Id: "e-1", Quantity: 2}},
	})
	seed(t, env, "recipes", models.Product{
		Id:        "p-1",
		Name:      "Pizza",
		ImageURL:  "pizza.png",
		Materials: []models.Material{{Id: "mat-1", Quantity: 1}},
	})
	seed(t, env, "categories", models.Category{Id: "c-1", Name: "Mains", Products: []models.Product{{Id: "p-1"}}})
	seed(t, env, "sales", models.SalesPerDay{Date: "2026-01-01", Orders: []models.SalesPerDayOrder{{Id: "o-1"}}})
	seed(t, env, "orders", models.Order{Id: "o-1", DisplayId: "A-1"})
	seed(t, env, "customers", models.Customer{Id: "cust-1", Name: "Alice"})
	seed(t, env, "users", services.BackupUser{
		ID:           primitive.NewObjectID(),
		Username:     "admin",
		PasswordHash: "hash",
		Roles:        []string{"superuser"},
	})

	require.NoError(t, os.WriteFile(filepath.Join(uploads, "pizza.png"), []byte("image"), 0o644))
}

func buildBackupHandlerZip(t *testing.T, env *testutil.TestEnv) string {
	t.Helper()

	svc := services.BackupService{Logger: env.Logger, Config: env.Config}
	pkg, err := svc.BuildExport(context.Background())
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "backups.zip")
	require.NoError(t, svc.WriteBackupZIP(context.Background(), &pkg, path))
	return path
}

func multipartBackupRequest(t *testing.T, target, zipPath string, fields map[string]string) *http.Request {
	t.Helper()

	data, err := os.ReadFile(zipPath)
	require.NoError(t, err)

	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	part, err := writer.CreateFormFile("file", "backups.zip")
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)

	for key, value := range fields {
		require.NoError(t, writer.WriteField(key, value))
	}
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, target, &buffer)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestBackupExportHandler(t *testing.T) {
	env := newHandlerEnv(t)
	env.Config.UploadsPath = t.TempDir()
	env.Config.BackupsPath = t.TempDir()

	seed(t, env, "materials", models.Material{Id: "mat-1", Name: "Flour", Entries: []models.MaterialEntry{{Id: "e-1", Quantity: 2}}})
	seed(t, env, "recipes", models.Product{Id: "p-1", Name: "Pizza"})
	seed(t, env, "categories", models.Category{Id: "c-1", Name: "Mains"})

	router := mux.NewRouter()
	router.HandleFunc("/api/backups/export", ExportBackup(env.Config, env.Logger)).Methods(http.MethodGet)

	rec := doRequest(t, router, http.MethodGet, "/api/backups/export", "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/zip", rec.Header().Get("Content-Type"))
	assert.Contains(t, rec.Header().Get("Content-Disposition"), "nutrix-backup-")
	assert.True(t, bytes.HasPrefix(rec.Body.Bytes(), []byte("PK")))
}

func TestBackupPreviewAndImportHandlers(t *testing.T) {
	env := newHandlerEnv(t)
	env.Config.UploadsPath = t.TempDir()
	env.Config.BackupsPath = t.TempDir()

	seedBackupHandlerData(t, env, env.Config.UploadsPath)
	zipPath := buildBackupHandlerZip(t, env)

	router := mux.NewRouter()
	router.HandleFunc("/api/backups/import/preview", PreviewBackupImport(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/backups/import", ImportBackup(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/backups/files/{filename}", DownloadBackupFile(env.Config, env.Logger)).Methods(http.MethodGet)

	previewReq := multipartBackupRequest(t, "/api/backups/import/preview", zipPath, nil)
	previewRec := serve(t, router, previewReq)
	require.Equal(t, http.StatusOK, previewRec.Code)

	var preview services.BackupPreview
	decodeData(t, previewRec, &preview)
	assert.Equal(t, 1, preview.Sections.Materials)
	assert.Equal(t, 1, preview.Sections.Products)
	assert.Equal(t, 1, preview.Sections.Categories)
	assert.Equal(t, 1, preview.Sections.Sales)
	assert.Equal(t, 1, preview.Sections.Orders)
	assert.Equal(t, 1, preview.Sections.Settings)
	assert.Equal(t, 1, preview.Sections.Users)
	assert.Equal(t, 1, preview.Sections.Customers)
	assert.True(t, preview.HasStock)
	assert.True(t, preview.HasImages)

	importReq := multipartBackupRequest(t, "/api/backups/import", zipPath, map[string]string{
		"sections":       "materials,products,categories,sales,settings,users,customers",
		"include_stock":  "true",
		"include_images": "true",
	})
	importRec := serve(t, router, importReq)
	require.Equal(t, http.StatusOK, importRec.Code)

	var result services.BackupImportResult
	decodeData(t, importRec, &result)
	assert.Equal(t, 1, result.Imported.Materials)
	assert.Equal(t, 1, result.Imported.Products)
	assert.Equal(t, 1, result.Imported.Categories)
	assert.Equal(t, 1, result.Imported.Sales)
	assert.Equal(t, 1, result.Imported.Orders)
	assert.Equal(t, 1, result.Imported.Settings)
	assert.Equal(t, 0, result.Imported.Users)
	assert.Equal(t, 1, result.Imported.Customers)
	require.NotEmpty(t, result.BackupFile)

	var restoredCustomer models.Customer
	require.NoError(t, env.Client.Database(env.Config.Databases[0].Database).Collection("customers").
		FindOne(context.Background(), bson.M{"id": "cust-1"}).Decode(&restoredCustomer))
	assert.Equal(t, "Alice", restoredCustomer.Name)
	var restoredUser services.BackupUser
	require.NoError(t, env.Client.Database(env.Config.Databases[0].Database).Collection("users").
		FindOne(context.Background(), bson.M{"username": "admin"}).Decode(&restoredUser))
	assert.Equal(t, "hash", restoredUser.PasswordHash)

	downloadRec := doRequest(t, router, http.MethodGet, "/api/backups/files/"+result.BackupFile, "")
	require.Equal(t, http.StatusOK, downloadRec.Code)
	assert.True(t, bytes.HasPrefix(downloadRec.Body.Bytes(), []byte("PK")))

	badNameRec := doRequest(t, router, http.MethodGet, "/api/backups/files/not-a-zip.txt", "")
	assert.Equal(t, http.StatusBadRequest, badNameRec.Code)

	missingRec := doRequest(t, router, http.MethodGet, "/api/backups/files/missing.zip", "")
	assert.Equal(t, http.StatusNotFound, missingRec.Code)
}

func TestBackupHandlerErrorPaths(t *testing.T) {
	env := newHandlerEnv(t)
	env.Config.UploadsPath = t.TempDir()
	env.Config.BackupsPath = t.TempDir()

	router := mux.NewRouter()
	router.HandleFunc("/api/backups/import/preview", PreviewBackupImport(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/backups/import", ImportBackup(env.Config, env.Logger)).Methods(http.MethodPost)

	rec := doRequest(t, router, http.MethodPost, "/api/backups/import/preview", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	badZip := filepath.Join(t.TempDir(), "bad.zip")
	require.NoError(t, os.WriteFile(badZip, []byte("not a zip"), 0o644))

	req := multipartBackupRequest(t, "/api/backups/import/preview", badZip, nil)
	rec = serve(t, router, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// A well-formed multipart body without a file field is rejected.
	var noFile bytes.Buffer
	writer := multipart.NewWriter(&noFile)
	require.NoError(t, writer.WriteField("sections", "products"))
	require.NoError(t, writer.Close())
	req, err := http.NewRequest(http.MethodPost, "/api/backups/import", &noFile)
	require.NoError(t, err)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec = serve(t, router, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	seed(t, env, "materials", models.Material{Id: "mat-keep", Name: "Keep"})
	zipPath := buildBackupHandlerZip(t, env)

	req = multipartBackupRequest(t, "/api/backups/import", zipPath, map[string]string{
		"sections": "products",
	})
	rec = serve(t, router, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Validation failed before the backup/wipe, so existing data is untouched.
	var material models.Material
	require.NoError(t, env.Client.Database(env.Config.Databases[0].Database).Collection("materials").
		FindOne(context.Background(), map[string]interface{}{"id": "mat-keep"}).Decode(&material))
}

func withRoles(req *http.Request, roles ...string) *http.Request {
	ctx := context.WithValue(req.Context(), middlewares.AuthContextKey, &middlewares.Claims{Roles: roles})
	return req.WithContext(ctx)
}

func readBackupPackageFromZIP(t *testing.T, data []byte) services.BackupPackage {
	t.Helper()

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	for _, file := range reader.File {
		if file.Name != "backup.json" {
			continue
		}
		rc, err := file.Open()
		require.NoError(t, err)
		defer func() { _ = rc.Close() }()

		raw, err := io.ReadAll(rc)
		require.NoError(t, err)

		var pkg services.BackupPackage
		require.NoError(t, json.Unmarshal(raw, &pkg))
		return pkg
	}

	t.Fatal("backup.json not found in archive")
	return services.BackupPackage{}
}

func TestBackupExportHandler_OmitsUsersForNonSuperuser(t *testing.T) {
	env := newHandlerEnv(t)
	env.Config.UploadsPath = t.TempDir()
	env.Config.BackupsPath = t.TempDir()
	env.Config.Auth.Enabled = true

	seed(t, env, "materials", models.Material{Id: "mat-1", Name: "Flour"})
	seed(t, env, "users", services.BackupUser{
		ID:           primitive.NewObjectID(),
		Username:     "admin",
		PasswordHash: "hash",
		Roles:        []string{"superuser"},
	})

	router := mux.NewRouter()
	router.HandleFunc("/api/backups/export", ExportBackup(env.Config, env.Logger)).Methods(http.MethodGet)

	adminReq := withRoles(httptest.NewRequest(http.MethodGet, "/api/backups/export", nil), "admin")
	adminRec := serve(t, router, adminReq)
	require.Equal(t, http.StatusOK, adminRec.Code)
	adminPkg := readBackupPackageFromZIP(t, adminRec.Body.Bytes())
	assert.Empty(t, adminPkg.Users)
	assert.Len(t, adminPkg.Materials, 1)

	superReq := withRoles(httptest.NewRequest(http.MethodGet, "/api/backups/export", nil), "superuser")
	superRec := serve(t, router, superReq)
	require.Equal(t, http.StatusOK, superRec.Code)
	superPkg := readBackupPackageFromZIP(t, superRec.Body.Bytes())
	require.Len(t, superPkg.Users, 1)
	assert.Equal(t, "admin", superPkg.Users[0].Username)
}

func TestBackupImportHandler_RejectsUsersForNonSuperuser(t *testing.T) {
	env := newHandlerEnv(t)
	env.Config.UploadsPath = t.TempDir()
	env.Config.BackupsPath = t.TempDir()
	env.Config.Auth.Enabled = true

	seedBackupHandlerData(t, env, env.Config.UploadsPath)
	zipWithUsers := buildBackupHandlerZip(t, env)

	router := mux.NewRouter()
	router.HandleFunc("/api/backups/import/preview", PreviewBackupImport(env.Config, env.Logger)).Methods(http.MethodPost)
	router.HandleFunc("/api/backups/import", ImportBackup(env.Config, env.Logger)).Methods(http.MethodPost)

	req := withRoles(multipartBackupRequest(t, "/api/backups/import", zipWithUsers, map[string]string{
		"sections": "customers",
	}), "admin")
	rec := serve(t, router, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "superuser")

	req = withRoles(multipartBackupRequest(t, "/api/backups/import", zipWithUsers, map[string]string{
		"sections": "users",
	}), "admin")
	rec = serve(t, router, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// A superuser may restore the users section.
	req = withRoles(multipartBackupRequest(t, "/api/backups/import", zipWithUsers, map[string]string{
		"sections": "customers",
	}), "superuser")
	rec = serve(t, router, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// Build an archive without user records; non-superuser admins may import it.
	svc := services.BackupService{Logger: env.Logger, Config: env.Config}
	pkg, err := svc.BuildExport(context.Background())
	require.NoError(t, err)
	pkg.Users = []services.BackupUser{}
	zipWithoutUsers := filepath.Join(t.TempDir(), "no-users.zip")
	require.NoError(t, svc.WriteBackupZIP(context.Background(), &pkg, zipWithoutUsers))

	req = withRoles(multipartBackupRequest(t, "/api/backups/import", zipWithoutUsers, map[string]string{
		"sections": "materials",
	}), "admin")
	rec = serve(t, router, req)
	require.Equal(t, http.StatusOK, rec.Code)
	rec = serve(t, router, withRoles(multipartBackupRequest(t, "/api/backups/import", zipWithoutUsers, map[string]string{
		"sections": "users",
	}), "admin"))
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestIsSuperuserRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	assert.True(t, isSuperuserRequest(config.Config{}, req))

	authConfig := config.Config{Auth: config.AuthConfig{Enabled: true}}
	assert.False(t, isSuperuserRequest(authConfig, req))
	assert.False(t, isSuperuserRequest(authConfig, withRoles(httptest.NewRequest(http.MethodGet, "/", nil), "admin")))
	assert.True(t, isSuperuserRequest(authConfig, withRoles(httptest.NewRequest(http.MethodGet, "/", nil), "superuser")))
}
