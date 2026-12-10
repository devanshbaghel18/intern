package platform

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
)

// BrowserHTTPClient implements domain.BrowserExecutor over HTTP with shared-secret and HMAC-SHA256 signing.
type BrowserHTTPClient struct {
	baseURL    string
	secret     string
	httpClient *http.Client
	nowFn      func() time.Time
}

// NewBrowserHTTPClient constructs a BrowserHTTPClient from runtime Config.
func NewBrowserHTTPClient(cfg config.Config) *BrowserHTTPClient {
	timeout := cfg.BrowserWorkerTimeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &BrowserHTTPClient{
		baseURL: strings.TrimRight(cfg.BrowserWorkerURL, "/"),
		secret:  cfg.BrowserWorkerSecret,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		nowFn: time.Now,
	}
}

// Execute sends a signed BrowserTaskRequest to POST /v1/tasks/execute.
func (c *BrowserHTTPClient) Execute(ctx context.Context, reqPayload domain.BrowserTaskRequest) (*domain.BrowserTaskResult, error) {
	if c.baseURL == "" {
		return nil, fmt.Errorf("%w: browser worker url is not configured", domain.ErrExternalSource)
	}
	body, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal browser task request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/tasks/execute", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create browser worker request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	c.applyAuthHeaders(req, body)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: browser worker execute request failed: %v", domain.ErrExternalSource, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("%w: read browser worker response: %v", domain.ErrExternalSource, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: browser worker returned status %d", domain.ErrExternalSource, resp.StatusCode)
	}

	var result domain.BrowserTaskResult
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("%w: decode browser task result: %v", domain.ErrExternalSource, err)
	}
	if result.TaskID != reqPayload.TaskID || result.ApplicationID != reqPayload.ApplicationID {
		return nil, fmt.Errorf("%w: browser task result ids mismatch", domain.ErrExternalSource)
	}
	return &result, nil
}

// Health verifies browser worker availability via GET /healthz.
func (c *BrowserHTTPClient) Health(ctx context.Context) error {
	if c.baseURL == "" {
		return fmt.Errorf("%w: browser worker url is not configured", domain.ErrExternalSource)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.baseURL+"/healthz", nil)
	if err != nil {
		return err
	}
	c.applyAuthHeaders(req, nil)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: browser worker health check failed: %v", domain.ErrExternalSource, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: browser worker health status %d", domain.ErrExternalSource, resp.StatusCode)
	}
	return nil
}

func (c *BrowserHTTPClient) applyAuthHeaders(req *http.Request, body []byte) {
	if c.secret == "" {
		return
	}
	ts := strconv.FormatInt(c.nowFn().UTC().Unix(), 10)
	req.Header.Set("X-Worker-Auth", c.secret)
	req.Header.Set("X-Worker-Timestamp", ts)

	mac := hmac.New(sha256.New, []byte(c.secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	req.Header.Set("X-Worker-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
}
