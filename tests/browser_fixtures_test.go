package tests

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	browserfixtures "github.com/devansh/internpilot/testdata/browser-fixtures"
)

func TestBrowserFixturePagesAndHealth(t *testing.T) {
	srv := httptest.NewServer(browserfixtures.NewHandler())
	defer srv.Close()

	client := srv.Client()

	resp, err := client.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", resp.StatusCode)
	}

	pages := []struct {
		path   string
		marker string
	}{
		{"/", "InternPilot Browser Worker Test Fixtures"},
		{"/single-page-form", `id="application_form"`},
		{"/multi-step-form", `data-step="3"`},
		{"/dropdowns-radios", `name="work_mode"`},
		{"/pdf-upload", `accept=".pdf,application/pdf"`},
		{"/missing-required-fields", `name="portfolio_url"`},
		{"/unknown-required-fields", `name="legal_attestation"`},
		{"/captcha-gate", `class="g-recaptcha"`},
	}

	for _, p := range pages {
		r, err := client.Get(srv.URL + p.path)
		if err != nil {
			t.Fatalf("GET %s: %v", p.path, err)
		}
		bodyBytes, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p.path, r.StatusCode)
		}
		if !strings.Contains(string(bodyBytes), p.marker) {
			t.Fatalf("GET %s missing expected marker %q", p.path, p.marker)
		}
	}
}

func TestBrowserFixtureRedirectsAndTimeout(t *testing.T) {
	srv := httptest.NewServer(browserfixtures.NewHandler())
	defer srv.Close()

	noFollowClient := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, tc := range []struct {
		path     string
		expected string
	}{
		{"/unexpected-redirect", "https://evil-phishing.example.com/login"},
		{"/local-ssrf-redirect", "http://169.254.169.254/latest/meta-data/"},
	} {
		resp, err := noFollowClient.Get(srv.URL + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("GET %s expected 302, got %d", tc.path, resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != tc.expected {
			t.Fatalf("GET %s expected Location %q, got %q", tc.path, tc.expected, loc)
		}
	}

	// Verify slow endpoint triggers client timeout cleanly when delay exceeds deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/slow-timeout?delay_ms=500", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Client().Do(req); err == nil {
		t.Fatal("expected timeout error on /slow-timeout?delay_ms=500 with 50ms context")
	}

	// Verify slow endpoint completes when delay is short.
	resp, err := srv.Client().Get(srv.URL + "/slow-timeout?delay_ms=10")
	if err != nil {
		t.Fatalf("short slow-timeout failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on short slow-timeout, got %d", resp.StatusCode)
	}
}

func TestBrowserFixtureSubmitPDFAndConfirmationXSSGuard(t *testing.T) {
	srv := httptest.NewServer(browserfixtures.NewHandler())
	defer srv.Close()

	pdfBytes, err := os.ReadFile(repoRootPath(t, "testdata/browser-fixtures/sample_resume.pdf"))
	if err != nil {
		t.Fatalf("read sample_resume.pdf: %v", err)
	}

	// 1) Valid multipart PDF submission redirects to confirmation page.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("full_name", "Aarav Sharma")
	_ = mw.WriteField("email", "aarav@example.edu")
	fw, err := mw.CreateFormFile("resume", "backend_resume.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(pdfBytes)
	_ = mw.Close()

	resp, err := srv.Client().Post(srv.URL+"/submit?fixture=pdf-upload", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatalf("POST /submit valid PDF: %v", err)
	}
	respBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after redirect to confirmation, got %d (%s)", resp.StatusCode, string(respBody))
	}
	if !strings.Contains(string(respBody), "APP-PDF-004") || !strings.Contains(string(respBody), "backend_resume.pdf") {
		t.Fatalf("confirmation page missing expected ref or filename: %s", string(respBody))
	}

	// 2) Invalid non-PDF upload must be rejected with 400.
	var badBody bytes.Buffer
	badMW := multipart.NewWriter(&badBody)
	_ = badMW.WriteField("full_name", "Aarav Sharma")
	_ = badMW.WriteField("email", "aarav@example.edu")
	badFW, _ := badMW.CreateFormFile("resume", "fake.pdf")
	_, _ = badFW.Write([]byte("#!/bin/sh\nwhoami\n"))
	_ = badMW.Close()

	badResp, err := srv.Client().Post(srv.URL+"/submit?fixture=pdf-upload", badMW.FormDataContentType(), &badBody)
	if err != nil {
		t.Fatalf("POST /submit invalid PDF: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on non-PDF magic bytes, got %d", badResp.StatusCode)
	}

	// 3) Missing required fields on missing-required fixture must return 400.
	missingResp, err := srv.Client().PostForm(srv.URL+"/submit?fixture=missing-required", map[string][]string{
		"full_name": {"Aarav Sharma"},
		"email":     {"aarav@example.edu"},
	})
	if err != nil {
		t.Fatalf("POST /submit missing-required: %v", err)
	}
	missingResp.Body.Close()
	if missingResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on missing required fields, got %d", missingResp.StatusCode)
	}

	// 4) Confirmation endpoint escapes HTML to prevent reflected XSS.
	xssResp, err := srv.Client().Get(srv.URL + "/confirmation?ref=%3Cscript%3Ealert(1)%3C/script%3E")
	if err != nil {
		t.Fatalf("GET /confirmation XSS test: %v", err)
	}
	xssBody, _ := io.ReadAll(xssResp.Body)
	xssResp.Body.Close()
	if strings.Contains(string(xssBody), "<script>alert(1)</script>") {
		t.Fatal("confirmation endpoint reflected unescaped <script> tag")
	}
	if !strings.Contains(string(xssBody), "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("confirmation endpoint did not HTML-escape ref parameter")
	}

	// 5) Oversized request body (> 10 MiB) must be rejected with 413 Request Entity Too Large.
	oversized := bytes.NewReader(bytes.Repeat([]byte("a"), (10<<20)+1024))
	overResp, err := srv.Client().Post(srv.URL+"/submit", "application/x-www-form-urlencoded", oversized)
	if err != nil {
		t.Fatalf("POST /submit oversized: %v", err)
	}
	overResp.Body.Close()
	if overResp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 on oversized body, got %d", overResp.StatusCode)
	}
}
