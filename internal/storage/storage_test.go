package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/domain"
)

func TestLocalObjectStorageRoundTripAndTraversalGuard(t *testing.T) {
	dir := t.TempDir()
	st, err := NewLocalObjectStorage(dir, "test-secret")
	if err != nil {
		t.Fatalf("NewLocalObjectStorage: %v", err)
	}

	ctx := context.Background()
	key := "tenants/t1/resumes/r1.pdf"
	payload := []byte("%PDF-1.4\nhello world")

	if err := st.PutObject(ctx, key, "application/pdf", payload); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	got, err := st.GetObject(ctx, key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("GetObject mismatch: got %q", got)
	}

	signed, err := st.SignedURL(ctx, key, 2*time.Minute)
	if err != nil || !strings.Contains(signed, "sig=") {
		t.Fatalf("SignedURL: %q err=%v", signed, err)
	}

	// Path traversal must fail.
	for _, badKey := range []string{"../etc/passwd", "../../secret", "", "/"} {
		if err := st.PutObject(ctx, badKey, "application/pdf", payload); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for key %q, got %v", badKey, err)
		}
	}

	if err := st.DeleteObject(ctx, key); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	if _, err := st.GetObject(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestS3ObjectStorageSigV4RoundTrip(t *testing.T) {
	var mu sync.Mutex
	objects := make(map[string][]byte)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		mu.Lock()
		defer mu.Unlock()

		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := objects[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	st, err := NewS3ObjectStorage(S3Config{
		Endpoint:  srv.URL,
		Bucket:    "internpilot-resumes",
		AccessKey: "minio-access",
		SecretKey: "minio-secret",
	})
	if err != nil {
		t.Fatalf("NewS3ObjectStorage: %v", err)
	}

	ctx := context.Background()
	key := "tenants/t1/resumes/doc.pdf"
	payload := []byte("%PDF-1.7\ns3-object")

	if err := st.PutObject(ctx, key, "application/pdf", payload); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	got, err := st.GetObject(ctx, key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("GetObject mismatch")
	}
	signed, err := st.SignedURL(ctx, key, 5*time.Minute)
	if err != nil || !strings.Contains(signed, "X-Amz-Signature=") || !strings.Contains(signed, "X-Amz-Algorithm=AWS4-HMAC-SHA256") {
		t.Fatalf("unexpected SignedURL: %q err=%v", signed, err)
	}
	if err := st.DeleteObject(ctx, key); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	if _, err := st.GetObject(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
