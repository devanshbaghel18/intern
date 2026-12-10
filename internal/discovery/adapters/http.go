package adapters

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
)

const maxAdapterBodyBytes = 10 * 1024 * 1024 // 10 MiB

// ErrUnsupportedSource indicates a careers page requires login, anti-bot verification,
// or lacks machine-readable postings and must be marked unsupported without bypassing.
var ErrUnsupportedSource = errors.New("unsupported or gated external careers source")

// NewHTTPClient returns a bounded HTTP client suitable for ATS polling.
func NewHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
	}
}

func fetchBytes(ctx context.Context, client *http.Client, targetURL string, accept string) ([]byte, int, string, error) {
	if client == nil {
		client = NewHTTPClient(20 * time.Second)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "InternPilot-Discovery/1.0")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, "", fmt.Errorf("%w: %v", domain.ErrExternalSource, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAdapterBodyBytes))
	if err != nil {
		return nil, resp.StatusCode, "", fmt.Errorf("%w: read body: %v", domain.ErrExternalSource, err)
	}
	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	return body, resp.StatusCode, etag, nil
}

func payloadHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func resolveBoardIdentifier(company domain.Company) string {
	if company.BoardIdentifier != nil && strings.TrimSpace(*company.BoardIdentifier) != "" {
		return strings.TrimSpace(*company.BoardIdentifier)
	}
	if company.CareersURL != nil && strings.TrimSpace(*company.CareersURL) != "" {
		if u, err := url.Parse(strings.TrimSpace(*company.CareersURL)); err == nil {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) > 0 && parts[0] != "" {
				return parts[0]
			}
		}
	}
	return strings.TrimSpace(company.Slug)
}

func strPtrIfNonEmpty(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
