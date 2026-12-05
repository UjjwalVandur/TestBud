package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/api/middleware"
	"github.com/UjjwalVandur/TestBud/internal/service"
)

type fakeSchemaService struct {
	input        service.UploadSchemaInput
	err          error
	listResult   []service.SchemaListItem
	listErr      error
	detailResult *service.SchemaDetailResult
	detailErr    error
}

func (f *fakeSchemaService) UploadSchema(_ context.Context, input service.UploadSchemaInput) (service.UploadSchemaResult, error) {
	f.input = input
	if f.err != nil {
		return service.UploadSchemaResult{}, f.err
	}
	return service.UploadSchemaResult{
		SchemaID:       uuid.New(),
		SchemaHash:     "schema-hash",
		OpenAPIVersion: "3.0.3",
		EndpointCount:  1,
	}, nil
}

func (f *fakeSchemaService) ListSchemas(_ context.Context, _ uuid.UUID, _ uuid.UUID) ([]service.SchemaListItem, error) {
	return f.listResult, f.listErr
}

func (f *fakeSchemaService) GetSchemaDetail(_ context.Context, _, _ uuid.UUID) (*service.SchemaDetailResult, error) {
	return f.detailResult, f.detailErr
}

func (f *fakeSchemaService) GetTestCasesByEndpoint(_ context.Context, _, _ uuid.UUID) ([]service.TestCaseDetail, error) {
	return nil, nil
}

func TestSchemaHandlerUpload(t *testing.T) {
	projectID := uuid.New()
	authenticatedUserID := uuid.New()

	tests := []struct {
		name       string
		form       map[string]string
		fileName   string
		fileBody   string
		uploader   *fakeSchemaService
		apiKey     string
		userID     uuid.UUID
		wantStatus int
	}{
		{
			name: "valid upload",
			form: map[string]string{
				"project_id": projectID.String(),
				"version":    "1.0.0",
			},
			fileName:   "openapi.json",
			fileBody:   `{"openapi":"3.0.3"}`,
			uploader:   &fakeSchemaService{},
			apiKey:     "test-key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusCreated,
		},
		{
			name: "missing file",
			form: map[string]string{
				"project_id": projectID.String(),
				"version":    "1.0.0",
			},
			uploader:   &fakeSchemaService{},
			apiKey:     "test-key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "invalid project id",
			form: map[string]string{
				"project_id": "not-a-uuid",
				"version":    "1.0.0",
			},
			fileName:   "openapi.json",
			fileBody:   `{}`,
			uploader:   &fakeSchemaService{},
			apiKey:     "test-key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "service validation error",
			form: map[string]string{
				"project_id": projectID.String(),
				"version":    "1.0.0",
			},
			fileName:   "openapi.json",
			fileBody:   `{}`,
			uploader:   &fakeSchemaService{err: service.Invalid("invalid schema: parse failed")},
			apiKey:     "test-key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "project owned by someone else returns 404",
			form: map[string]string{
				"project_id": projectID.String(),
				"version":    "1.0.0",
			},
			fileName:   "openapi.json",
			fileBody:   `{}`,
			uploader:   &fakeSchemaService{err: service.NotFound("project")},
			apiKey:     "test-key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusNotFound,
		},
		{
			name: "internal error returns 500 without details",
			form: map[string]string{
				"project_id": projectID.String(),
				"version":    "1.0.0",
			},
			fileName:   "openapi.json",
			fileBody:   `{}`,
			uploader:   &fakeSchemaService{err: errors.New("pq: connection refused to 10.0.0.3")},
			apiKey:     "test-key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "missing api key returns 401",
			form: map[string]string{
				"project_id": projectID.String(),
				"version":    "1.0.0",
			},
			fileName:   "openapi.json",
			fileBody:   `{}`,
			uploader:   &fakeSchemaService{},
			apiKey:     "",
			userID:     uuid.Nil,
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			router := gin.New()

			lookup := fakeUserLookup{userID: tt.userID}
			api := router.Group("/api")
			api.Use(middleware.AuthMiddleware(lookup, nil))
			api.POST("/schemas", NewSchemaHandler(tt.uploader).Upload)

			body, contentType := multipartBody(t, tt.form, tt.fileName, tt.fileBody)
			req := httptest.NewRequest(http.MethodPost, "/api/schemas", body)
			req.Header.Set("Content-Type", contentType)
			if tt.apiKey != "" {
				req.Header.Set("X-API-Key", tt.apiKey)
			}

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantStatus == http.StatusInternalServerError && bytes.Contains(rec.Body.Bytes(), []byte("10.0.0.3")) {
				t.Fatalf("internal error details leaked to client: %s", rec.Body.String())
			}
			if tt.wantStatus == http.StatusCreated {
				var response service.UploadSchemaResult
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if response.EndpointCount != 1 {
					t.Fatalf("EndpointCount = %d, want 1", response.EndpointCount)
				}
				if string(tt.uploader.input.RawBytes) != tt.fileBody {
					t.Fatalf("RawBytes = %q, want %q", string(tt.uploader.input.RawBytes), tt.fileBody)
				}
				// Verify uploaded_by comes from auth context, not form input.
				if tt.uploader.input.UploadedBy != tt.userID {
					t.Fatalf("UploadedBy = %v, want %v (from auth context)", tt.uploader.input.UploadedBy, tt.userID)
				}
			}
		})
	}
}

func multipartBody(t *testing.T, fields map[string]string, fileName, fileBody string) (*bytes.Buffer, string) {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if fileName != "" {
		part, err := writer.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := part.Write([]byte(fileBody)); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	return body, writer.FormDataContentType()
}

func TestSchemaHandlerList(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticatedUserID := uuid.New()
	items := []service.SchemaListItem{
		{SchemaID: uuid.New(), Version: "1.0.0", EndpointCount: 3},
	}

	tests := []struct {
		name       string
		lister     *fakeSchemaService
		apiKey     string
		userID     uuid.UUID
		query      string
		wantStatus int
	}{
		{
			name:       "success",
			lister:     &fakeSchemaService{listResult: items},
			apiKey:     "key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusOK,
		},
		{
			name:       "no auth returns 401",
			lister:     &fakeSchemaService{listResult: items},
			apiKey:     "",
			userID:     uuid.Nil,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid project_id query param",
			lister:     &fakeSchemaService{listResult: items},
			apiKey:     "key",
			userID:     authenticatedUserID,
			query:      "?project_id=bad",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "service error",
			lister:     &fakeSchemaService{listErr: errors.New("db down")},
			apiKey:     "key",
			userID:     authenticatedUserID,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			lookup := fakeUserLookup{userID: tt.userID}
			api := router.Group("/api")
			api.Use(middleware.AuthMiddleware(lookup, nil))
			api.GET("/schemas", NewSchemaHandler(tt.lister).List)

			req := httptest.NewRequest(http.MethodGet, "/api/schemas"+tt.query, nil)
			if tt.apiKey != "" {
				req.Header.Set("X-API-Key", tt.apiKey)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestSchemaHandlerGetByID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schemaID := uuid.New()
	authenticatedUserID := uuid.New()

	tests := []struct {
		name       string
		id         string
		lister     *fakeSchemaService
		wantStatus int
	}{
		{
			name: "success",
			id:   schemaID.String(),
			lister: &fakeSchemaService{
				detailResult: &service.SchemaDetailResult{
					SchemaID: schemaID,
					Version:  "1.0.0",
				},
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid uuid",
			id:         "not-a-uuid",
			lister:     &fakeSchemaService{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "not found",
			id:         schemaID.String(),
			lister:     &fakeSchemaService{detailErr: service.ErrSchemaNotFound},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			lookup := fakeUserLookup{userID: authenticatedUserID}
			api := router.Group("/api")
			api.Use(middleware.AuthMiddleware(lookup, nil))
			api.GET("/schemas/:id", NewSchemaHandler(tt.lister).GetByID)

			req := httptest.NewRequest(http.MethodGet, "/api/schemas/"+tt.id, nil)
			req.Header.Set("X-API-Key", "key")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}
