package llm

import (
	"net/http"

	openai "github.com/sashabaranov/go-openai"
)

// basetenTransport rewrites the Authorization header from "Bearer <key>"
// to "Api-Key <key>" for Baseten's API format.
type basetenTransport struct {
	base   http.RoundTripper
	apiKey string
}

func (t *basetenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Api-Key "+t.apiKey)
	return t.base.RoundTrip(req)
}

// NewClient creates an OpenAI-compatible client configured for Baseten inference.
func NewClient(apiKey, baseURL string) *openai.Client {
	transport := &basetenTransport{
		base:   http.DefaultTransport,
		apiKey: apiKey,
	}

	httpClient := &http.Client{Transport: transport}

	cfg := openai.DefaultConfig(apiKey)
	cfg.BaseURL = baseURL
	cfg.HTTPClient = httpClient

	return openai.NewClientWithConfig(cfg)
}
