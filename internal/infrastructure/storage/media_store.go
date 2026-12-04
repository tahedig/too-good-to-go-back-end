package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// MediaStore persists uploaded vendor media objects and returns their public URL.
type MediaStore interface {
	PutObject(ctx context.Context, key, contentType string, data []byte) (string, error)
}

// LocalMediaStore saves uploaded files to a local directory on disk.
type LocalMediaStore struct {
	dir       string
	publicURL string
}

// NewLocalMediaStore creates a LocalMediaStore rooted at dir.
func NewLocalMediaStore(dir, publicURL string) *LocalMediaStore {
	if publicURL == "" {
		publicURL = "/media"
	}
	return &LocalMediaStore{
		dir:       dir,
		publicURL: strings.TrimRight(publicURL, "/"),
	}
}

func (s *LocalMediaStore) PutObject(_ context.Context, key, _ string, data []byte) (string, error) {
	clean := filepath.Base(key)
	if err := os.MkdirAll(s.dir, 0o750); err != nil {
		return "", fmt.Errorf("create media dir: %w", err)
	}
	dst := filepath.Join(s.dir, clean)
	if err := os.WriteFile(dst, data, 0o640); err != nil {
		return "", fmt.Errorf("write media file: %w", err)
	}
	return s.publicURL + "/" + clean, nil
}

// MinIOConfig configures S3-compatible MinIO object storage.
type MinIOConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	PublicURL string
	UseSSL    bool
}

// MinIOMediaStore uploads objects to MinIO using AWS Signature Version 4.
type MinIOMediaStore struct {
	cfg         MinIOConfig
	client      *http.Client
	bucketMu    sync.Mutex
	bucketReady bool
}

// NewMinIOMediaStore creates a MinIOMediaStore.
func NewMinIOMediaStore(cfg MinIOConfig) *MinIOMediaStore {
	scheme := "http"
	if cfg.UseSSL {
		scheme = "https"
	}
	ep := strings.TrimSpace(cfg.Endpoint)
	if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
		ep = scheme + "://" + ep
	}
	cfg.Endpoint = strings.TrimRight(ep, "/")
	if cfg.Bucket == "" {
		cfg.Bucket = "tgtg-media"
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = cfg.Endpoint + "/" + cfg.Bucket
	} else {
		cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	}
	return &MinIOMediaStore{
		cfg:    cfg,
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *MinIOMediaStore) PutObject(ctx context.Context, key, contentType string, data []byte) (string, error) {
	if err := s.ensureBucketReady(ctx); err != nil {
		return "", err
	}

	objectKey := strings.TrimLeft(key, "/")
	targetURL := s.cfg.Endpoint + "/" + s.cfg.Bucket + "/" + objectKey
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("build minio put request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	if err := s.signS3V4(req, data); err != nil {
		return "", err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("minio put object: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("minio put object status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return s.cfg.PublicURL + "/" + objectKey, nil
}

func (s *MinIOMediaStore) ensureBucketReady(ctx context.Context) error {
	s.bucketMu.Lock()
	defer s.bucketMu.Unlock()
	if s.bucketReady {
		return nil
	}
	if err := s.ensureBucket(ctx); err != nil {
		return err
	}
	s.bucketReady = true
	return nil
}

func (s *MinIOMediaStore) ensureBucket(ctx context.Context) error {
	targetURL := s.cfg.Endpoint + "/" + s.cfg.Bucket
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, nil)
	if err != nil {
		return fmt.Errorf("build minio bucket request: %w", err)
	}
	if err := s.signS3V4(req, nil); err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("minio create bucket: %w", err)
	}
	defer resp.Body.Close()
	// 200 OK or 409 Conflict (BucketAlreadyOwnedByYou / BucketAlreadyExists) are both fine.
	if resp.StatusCode >= 200 && resp.StatusCode < 300 || resp.StatusCode == http.StatusConflict {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return fmt.Errorf("minio ensure bucket status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func (s *MinIOMediaStore) signS3V4(req *http.Request, payload []byte) error {
	u, err := url.Parse(req.URL.String())
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	region := "us-east-1"
	service := "s3"

	sum := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(sum[:])

	req.Header.Set("Host", u.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalHeaders, signedHeaders := buildCanonicalHeaders(req)
	canonicalRequest := strings.Join([]string{
		req.Method,
		u.EscapedPath(),
		u.RawQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	crSum := sha256.Sum256([]byte(canonicalRequest))
	scope := dateStamp + "/" + region + "/" + service + "/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crSum[:]),
	}, "\n")

	signingKey := hmacSHA256(
		hmacSHA256(
			hmacSHA256(
				hmacSHA256([]byte("AWS4"+s.cfg.SecretKey), dateStamp),
				region,
			),
			service,
		),
		"aws4_request",
	)
	sig := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.cfg.AccessKey, scope, signedHeaders, sig)
	req.Header.Set("Authorization", authHeader)
	return nil
}

func buildCanonicalHeaders(req *http.Request) (string, string) {
	keys := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	if req.Header.Get("Content-Type") != "" {
		keys = append(keys, "content-type")
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		val := req.Header.Get(k)
		if k == "host" && val == "" {
			val = req.URL.Host
		}
		b.WriteString(k)
		b.WriteByte(':')
		b.WriteString(strings.TrimSpace(val))
		b.WriteByte('\n')
	}
	return b.String(), strings.Join(keys, ";")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}
