package embedding

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
)

// VectorDim matches the vector(1536) column in PostgreSQL.
const VectorDim = 1536

var persianNormalizer = strings.NewReplacer(
	"ي", "ی",
	"ى", "ی",
	"ك", "ک",
	"ة", "ه",
	"\u200c", " ",
	"\u200d", "",
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
	"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
	"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
)

// NormalizeText normalizes Persian/Arabic characters and whitespace for consistent
// embeddings and cache keys.
func NormalizeText(s string) string {
	s = persianNormalizer.Replace(strings.TrimSpace(s))
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// FormatVectorLiteral formats a float32 slice as a pgvector text literal (`[0.1,0.2,...]`).
func FormatVectorLiteral(vec []float32) string {
	if len(vec) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(vec)*10 + 2)
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(v), 'f', 6, 32))
	}
	b.WriteByte(']')
	return b.String()
}

type Client struct {
	provider string
	apiKey   string
	baseURL  string
	model    string
	cacheTTL time.Duration
	keyPref  string
	http     *http.Client
	redis    *redis.Client
}

// NewClient creates an EmbeddingService from config. When provider is "none" (or
// an API-key provider is missing its key), Enabled() returns false.
func NewClient(cfg *bootstrap.Config, rdb *redis.Client) serviceinterface.EmbeddingService {
	if cfg == nil {
		return &Client{provider: "none"}
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.EmbeddingProvider))
	if provider == "" {
		provider = "none"
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.EmbeddingBaseURL), "/")
	model := strings.TrimSpace(cfg.EmbeddingModel)

	switch provider {
	case "openai":
		if baseURL == "" {
			baseURL = "https://api.openai.com/v1"
		}
		if model == "" {
			model = "text-embedding-3-small"
		}
	case "gemini":
		if baseURL == "" {
			baseURL = "https://generativelanguage.googleapis.com/v1beta"
		}
		if model == "" {
			model = "gemini-embedding-001"
		}
	case "ollama":
		if baseURL == "" {
			baseURL = "http://localhost:11434"
		}
		if model == "" {
			model = "bge-m3"
		}
	default:
		provider = "none"
	}

	timeout := cfg.EmbeddingTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	cacheTTL := cfg.EmbeddingCacheTTL
	if cacheTTL <= 0 {
		cacheTTL = 24 * time.Hour
	}

	return &Client{
		provider: provider,
		apiKey:   strings.TrimSpace(cfg.EmbeddingAPIKey),
		baseURL:  baseURL,
		model:    model,
		cacheTTL: cacheTTL,
		keyPref:  cfg.RedisKeyPrefix,
		http:     &http.Client{Timeout: timeout},
		redis:    rdb,
	}
}

func (c *Client) Enabled() bool {
	if c == nil || c.provider == "none" {
		return false
	}
	if (c.provider == "openai" || c.provider == "gemini") && c.apiKey == "" {
		return false
	}
	return true
}

func (c *Client) ModelID() string {
	if !c.Enabled() {
		return ""
	}
	return c.provider + ":" + c.model
}

func (c *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	if !c.Enabled() {
		return nil, errors.New("embedding service is disabled")
	}
	norm := NormalizeText(text)
	if norm == "" {
		return nil, errors.New("empty text")
	}

	cacheKey := c.cacheKey(norm)
	if c.redis != nil {
		if raw, err := c.redis.Get(ctx, cacheKey).Bytes(); err == nil {
			var cached []float32
			if json.Unmarshal(raw, &cached) == nil && len(cached) == VectorDim {
				return cached, nil
			}
		}
	}

	var (
		rawVec []float32
		err    error
	)
	switch c.provider {
	case "openai":
		rawVec, err = c.embedOpenAI(ctx, norm)
	case "gemini":
		rawVec, err = c.embedGemini(ctx, norm)
	case "ollama":
		rawVec, err = c.embedOllama(ctx, norm)
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q", c.provider)
	}
	if err != nil {
		return nil, err
	}

	vec := fitAndNormalize(rawVec, VectorDim)
	if c.redis != nil {
		if data, err := json.Marshal(vec); err == nil {
			_ = c.redis.Set(ctx, cacheKey, data, c.cacheTTL).Err()
		}
	}
	return vec, nil
}

func (c *Client) cacheKey(norm string) string {
	sum := sha256.Sum256([]byte(norm))
	return fmt.Sprintf("%semb:v1:%s:%s:%s", c.keyPref, c.provider, c.model, hex.EncodeToString(sum[:]))
}

func (c *Client) embedOpenAI(ctx context.Context, text string) ([]float32, error) {
	body := map[string]any{
		"model":      c.model,
		"input":      text,
		"dimensions": VectorDim,
	}
	var resp struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	headers := map[string]string{"Authorization": "Bearer " + c.apiKey}
	if err := c.postJSON(ctx, c.baseURL+"/embeddings", headers, body, &resp); err != nil {
		return nil, err
	}
	if len(resp.Data) == 0 || len(resp.Data[0].Embedding) == 0 {
		return nil, errors.New("openai returned empty embedding")
	}
	return resp.Data[0].Embedding, nil
}

func (c *Client) embedGemini(ctx context.Context, text string) ([]float32, error) {
	body := map[string]any{
		"model": "models/" + c.model,
		"content": map[string]any{
			"parts": []map[string]string{{"text": text}},
		},
		"outputDimensionality": VectorDim,
	}
	var resp struct {
		Embedding struct {
			Values []float32 `json:"values"`
		} `json:"embedding"`
	}
	url := fmt.Sprintf("%s/models/%s:embedContent", c.baseURL, c.model)
	headers := map[string]string{"x-goog-api-key": c.apiKey}
	if err := c.postJSON(ctx, url, headers, body, &resp); err != nil {
		return nil, err
	}
	if len(resp.Embedding.Values) == 0 {
		return nil, errors.New("gemini returned empty embedding")
	}
	return resp.Embedding.Values, nil
}

func (c *Client) embedOllama(ctx context.Context, text string) ([]float32, error) {
	body := map[string]any{
		"model": c.model,
		"input": text,
	}
	var resp struct {
		Embeddings [][]float32 `json:"embeddings"`
		Embedding  []float32   `json:"embedding"`
	}
	if err := c.postJSON(ctx, c.baseURL+"/api/embed", nil, body, &resp); err != nil {
		return nil, err
	}
	if len(resp.Embeddings) > 0 && len(resp.Embeddings[0]) > 0 {
		return resp.Embeddings[0], nil
	}
	if len(resp.Embedding) > 0 {
		return resp.Embedding, nil
	}
	return nil, errors.New("ollama returned empty embedding")
}

func (c *Client) postJSON(ctx context.Context, url string, headers map[string]string, payload any, out any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("embedding request failed (%d): %s", res.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	return json.Unmarshal(respBytes, out)
}

// fitAndNormalize pads (or truncates) v to dim and L2-normalizes it so cosine
// similarity in pgvector works consistently across different model dimensions.
func fitAndNormalize(v []float32, dim int) []float32 {
	out := make([]float32, dim)
	n := len(v)
	if n > dim {
		n = dim
	}
	var normSq float64
	for i := 0; i < n; i++ {
		val := float64(v[i])
		out[i] = v[i]
		normSq += val * val
	}
	if normSq == 0 {
		return out
	}
	invNorm := float32(1.0 / math.Sqrt(normSq))
	for i := 0; i < n; i++ {
		out[i] *= invNorm
	}
	return out
}
