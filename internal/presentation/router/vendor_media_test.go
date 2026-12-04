package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/memory"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/storage"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/token"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/router"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

// 1x1 PNG bytes
var tinyPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

func multipartImageReq(t *testing.T, path, auth, field, filename string, payload []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(payload); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	return req
}

func TestVendorMediaUploadLocalAndMinIO(t *testing.T) {
	log := logger.New("error", &bytes.Buffer{})
	sessions := service.NewSessionService(
		memory.NewUserRepository(),
		token.NewJWTManager(rbacSecret, rbacIssuer, time.Hour),
		map[string]enum.Role{rbacVendorPhone: enum.RoleVendor},
		log,
	)
	vAuth, _ := sessions.Login(context.Background(), rbacVendorPhone)
	cAuth, _ := sessions.Login(context.Background(), rbacCustomerPhone)
	vBearer := "Bearer " + vAuth.AccessToken
	cBearer := "Bearer " + cAuth.AccessToken

	dir := t.TempDir()
	r, err := router.New(
		&bootstrap.Config{MediaLocalDir: dir},
		log,
		middleware.NewErrorHandler(log),
		middleware.NewAuthMiddleware(sessions),
		nil,
		router.Handlers{
			Health:      handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
			Auth:        handler.NewAuthHandler(nil, nil),
			VendorMedia: handler.NewVendorMediaHandler(storage.NewLocalMediaStore(dir, "/media"), 1<<20),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	// Customer forbidden
	w := httptest.NewRecorder()
	r.ServeHTTP(w, multipartImageReq(t, "/vendor/media", cBearer, "file", "a.png", tinyPNG))
	if w.Code != http.StatusForbidden {
		t.Fatalf("customer upload: got %d, want 403", w.Code)
	}

	// Non-image rejected
	w = httptest.NewRecorder()
	r.ServeHTTP(w, multipartImageReq(t, "/vendor/media", vBearer, "file", "bad.txt", []byte("not an image")))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("non-image upload: got %d, want 400", w.Code)
	}

	// Valid PNG upload
	w = httptest.NewRecorder()
	r.ServeHTTP(w, multipartImageReq(t, "/vendor/media", vBearer, "file", "bag.png", tinyPNG))
	if w.Code != http.StatusCreated {
		t.Fatalf("valid upload: %d %s", w.Code, w.Body.String())
	}
	var res dto.VendorMediaUploadResponse
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if !strings.HasPrefix(res.URL, "/media/") || res.ContentType != "image/png" || res.Size != int64(len(tinyPNG)) {
		t.Fatalf("unexpected upload response: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.Base(res.URL))); err != nil {
		t.Fatalf("uploaded file missing on disk: %v", err)
	}

	// MinIO S3v4 PUT test against mock MinIO HTTP server (verifying transient bucket error is retried)
	var gotBucket, gotObj, gotAuth string
	bucketAttempts := 0
	minioSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && r.URL.Path == "/tgtg-media" {
			bucketAttempts++
			if bucketAttempts == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
			gotBucket = r.URL.Path
			return
		}
		if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/tgtg-media/") {
			gotObj = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer minioSrv.Close()

	ms := storage.NewMinIOMediaStore(storage.MinIOConfig{
		Endpoint:  minioSrv.URL,
		AccessKey: "minioadmin",
		SecretKey: "minioadmin",
		Bucket:    "tgtg-media",
		PublicURL: "https://cdn.example.com/tgtg-media",
	})
	if _, err := ms.PutObject(context.Background(), "first-fail.png", "image/png", tinyPNG); err == nil {
		t.Fatal("expected error on transient 503 during bucket creation")
	}
	url, err := ms.PutObject(context.Background(), "test-img.png", "image/png", tinyPNG)
	if err != nil {
		t.Fatalf("MinIOMediaStore PutObject retry error: %v", err)
	}
	if bucketAttempts != 2 || gotBucket != "/tgtg-media" || gotObj != "/tgtg-media/test-img.png" || !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 ") || url != "https://cdn.example.com/tgtg-media/test-img.png" {
		t.Fatalf("unexpected MinIO interaction: attempts=%d bucket=%q obj=%q auth=%q url=%q", bucketAttempts, gotBucket, gotObj, gotAuth, url)
	}
}
