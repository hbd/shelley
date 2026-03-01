package llm

import (
	"net/http"
	"strings"

	openai "github.com/sashabaranov/go-openai"
)

// apiKeyTransport rewrites the Authorization header to "Api-Key <key>"
// for providers (like Baseten) that use a non-Bearer auth format.
type apiKeyTransport struct {
	base   http.RoundTripper
	apiKey string
}

func (t *apiKeyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Api-Key "+t.apiKey)
	return t.base.RoundTrip(req)
}

// NewClient creates an OpenAI-compatible client. For Baseten URLs, the auth
// header is rewritten from Bearer to Api-Key format automatically.
func NewClient(apiKey, baseURL string) *openai.Client {
	cfg := openai.DefaultConfig(apiKey)
	cfg.BaseURL = baseURL

	if strings.Contains(baseURL, "baseten") {
		cfg.HTTPClient = &http.Client{
			Transport: &apiKeyTransport{
				base:   http.DefaultTransport,
				apiKey: apiKey,
			},
		}
	}

	return openai.NewClientWithConfig(cfg)
}
