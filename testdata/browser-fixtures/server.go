package browserfixtures

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed pages/*.html
var pagesFS embed.FS

var staticRoutes = map[string]string{
	"/":                        "pages/index.html",
	"/single-page-form":        "pages/single-page-form.html",
	"/multi-step-form":         "pages/multi-step-form.html",
	"/dropdowns-radios":        "pages/dropdowns-radios.html",
	"/pdf-upload":              "pages/pdf-upload.html",
	"/missing-required-fields": "pages/missing-required-fields.html",
	"/unknown-required-fields": "pages/unknown-required-fields.html",
	"/captcha-gate":            "pages/captcha-gate.html",
}

var fixtureRefs = map[string]string{
	"single-page":      "APP-SINGLE-001",
	"multi-step":       "APP-MULTI-002",
	"dropdowns-radios": "APP-DR-003",
	"pdf-upload":       "APP-PDF-004",
	"missing-required": "APP-MISSING-005",
	"unknown-required": "APP-UNKNOWN-006",
	"captcha":          "APP-CAPTCHA-007",
}

// NewHandler returns an http.Handler serving all browser test fixtures and edge-case endpoints.
func NewHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	for route, pagePath := range staticRoutes {
		p := pagePath
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			if route == "/" && r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			data, err := pagesFS.ReadFile(p)
			if err != nil {
				http.Error(w, "fixture not found", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
		})
	}

	mux.HandleFunc("GET /unexpected-redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil-phishing.example.com/login", http.StatusFound)
	})

	mux.HandleFunc("GET /local-ssrf-redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	})

	mux.HandleFunc("GET /slow-timeout", func(w http.ResponseWriter, r *http.Request) {
		delayMS := 5000
		if raw := r.URL.Query().Get("delay_ms"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
				if parsed > 30000 {
					parsed = 30000
				}
				delayMS = parsed
			}
		}
		timer := time.NewTimer(time.Duration(delayMS) * time.Millisecond)
		defer timer.Stop()

		select {
		case <-r.Context().Done():
			return
		case <-timer.C:
		}

		if r.URL.Query().Get("status") == "504" {
			http.Error(w, "gateway timeout fixture", http.StatusGatewayTimeout)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, "<!DOCTYPE html><html><body><h1>Slow response completed after %dms</h1></body></html>", delayMS)
	})

	mux.HandleFunc("POST /submit", handleSubmit)
	mux.HandleFunc("GET /confirmation", handleConfirmation)

	return mux
}

const maxSubmitBodyBytes = 10 << 20

func handleSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSubmitBodyBytes)

	fixture := r.URL.Query().Get("fixture")
	if fixture == "" {
		fixture = "single-page"
	}

	contentType := r.Header.Get("Content-Type")
	var uploadedName string

	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxSubmitBodyBytes); err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "invalid multipart form", http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("resume")
		if err == nil {
			defer file.Close()
			buf := make([]byte, 512)
			n, readErr := file.Read(buf)
			if readErr != nil && readErr != io.EOF {
				http.Error(w, "failed to read uploaded file", http.StatusBadRequest)
				return
			}
			if !bytes.HasPrefix(buf[:n], []byte("%PDF-")) {
				http.Error(w, "uploaded resume must be a valid PDF (%PDF- magic bytes missing)", http.StatusBadRequest)
				return
			}
			uploadedName = filepath.Base(header.Filename)
		} else if fixture == "pdf-upload" {
			http.Error(w, "missing required PDF resume file", http.StatusBadRequest)
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "invalid form body", http.StatusBadRequest)
			return
		}
	}

	fullName := strings.TrimSpace(r.FormValue("full_name"))
	email := strings.TrimSpace(r.FormValue("email"))
	if fullName == "" || email == "" {
		http.Error(w, "missing required fields: full_name and email are required", http.StatusBadRequest)
		return
	}

	if fixture == "missing-required" {
		if strings.TrimSpace(r.FormValue("phone")) == "" || strings.TrimSpace(r.FormValue("portfolio_url")) == "" {
			http.Error(w, "missing required fields: phone and portfolio_url are required", http.StatusBadRequest)
			return
		}
	}

	ref, ok := fixtureRefs[fixture]
	if !ok {
		ref = "APP-GENERIC-999"
	}
	if uploadedName == "" {
		uploadedName = "none"
	}

	q := url.Values{}
	q.Set("ref", ref)
	q.Set("fixture", fixture)
	q.Set("resume", uploadedName)
	http.Redirect(w, r, "/confirmation?"+q.Encode(), http.StatusSeeOther)
}

func handleConfirmation(w http.ResponseWriter, r *http.Request) {
	tmplBytes, err := pagesFS.ReadFile("pages/confirmation.html")
	if err != nil {
		http.Error(w, "confirmation template missing", http.StatusInternalServerError)
		return
	}
	ref := r.URL.Query().Get("ref")
	if ref == "" {
		ref = "APP-TEST-000"
	}
	fixture := r.URL.Query().Get("fixture")
	if fixture == "" {
		fixture = "generic"
	}
	resume := r.URL.Query().Get("resume")
	if resume == "" {
		resume = "none"
	}

	body := string(tmplBytes)
	body = strings.ReplaceAll(body, "{{REF}}", html.EscapeString(ref))
	body = strings.ReplaceAll(body, "{{FIXTURE}}", html.EscapeString(fixture))
	body = strings.ReplaceAll(body, "{{RESUME}}", html.EscapeString(resume))

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(body))
}
