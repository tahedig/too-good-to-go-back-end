package embedding

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNormalizeText(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  نان\u200cسنگك   يخچال  ", "نان سنگک یخچال"},
		{"شيريني\u200d تر و ة", "شیرینی تر و ه"},
		{"كباب  ى", "کباب ی"},
	}
	for _, tc := range cases {
		if got := NormalizeText(tc.in); got != tc.want {
			t.Fatalf("NormalizeText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestClientDisabledByDefault(t *testing.T) {
	c := NewClient(&bootstrap.Config{EmbeddingProvider: "none"}, nil)
	if c.Enabled() || c.ModelID() != "" {
		t.Fatal("expected Enabled() == false and empty ModelID() for none provider")
	}
	cOpenAI := NewClient(&bootstrap.Config{EmbeddingProvider: "openai"}, nil)
	if cOpenAI.Enabled() || cOpenAI.ModelID() != "" {
		t.Fatal("expected Enabled() == false and empty ModelID() when openai api key is empty")
	}
}

func TestClientProvidersAndNormalization(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		handler  http.HandlerFunc
	}{
		{
			name:     "openai",
			provider: "openai",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer test-key" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []map[string]any{{"embedding": []float32{3, 4}}},
				})
			},
		},
		{
			name:     "gemini",
			provider: "gemini",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("x-goog-api-key") != "test-key" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"embedding": map[string]any{"values": []float32{3, 4}},
				})
			},
		},
		{
			name:     "ollama",
			provider: "ollama",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"embeddings": [][]float32{{3, 4}},
				})
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient(&bootstrap.Config{
				EmbeddingProvider: tc.provider,
				EmbeddingAPIKey:   "test-key",
				EmbeddingBaseURL:  "http://mock.local",
				EmbeddingTimeout:  2 * time.Second,
			}, nil).(*Client)
			c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				rec := httptest.NewRecorder()
				tc.handler(rec, r)
				res := rec.Result()
				if res.Body == nil {
					res.Body = io.NopCloser(nil)
				}
				return res, nil
			})
			if !c.Enabled() {
				t.Fatalf("expected Enabled() == true for %s", tc.provider)
			}
			vec, err := c.Embed(context.Background(), "شیرینی")
			if err != nil {
				t.Fatalf("Embed() error = %v", err)
			}
			if len(vec) != VectorDim {
				t.Fatalf("len(vec) = %d, want %d", len(vec), VectorDim)
			}
			if math.Abs(float64(vec[0])-0.6) > 1e-5 || math.Abs(float64(vec[1])-0.8) > 1e-5 {
				t.Fatalf("expected normalized [0.6, 0.8, 0...], got [%v, %v]", vec[0], vec[1])
			}
		})
	}
}
