package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
)

// NewObjectStorage constructs the configured ObjectStorage backend ("local" or "s3").
func NewObjectStorage(cfg config.Config) (domain.ObjectStorage, error) {
	if strings.EqualFold(strings.TrimSpace(cfg.ObjectStorageProvider), "s3") {
		return NewS3ObjectStorage(S3Config{
			Endpoint:  cfg.S3Endpoint,
			Bucket:    cfg.S3Bucket,
			AccessKey: cfg.S3AccessKey,
			SecretKey: cfg.S3SecretKey,
			UseSSL:    cfg.S3UseSSL,
		})
	}
	return NewLocalObjectStorage(cfg.ResumeStorageDir, cfg.BrowserWorkerSecret)
}

// LocalObjectStorage persists private objects on the local filesystem with 0700/0600 permissions.
type LocalObjectStorage struct {
	baseDir       string
	signingSecret []byte
}

var _ domain.ObjectStorage = (*LocalObjectStorage)(nil)

// NewLocalObjectStorage creates a LocalObjectStorage rooted at baseDir.
func NewLocalObjectStorage(baseDir, signingSecret string) (*LocalObjectStorage, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = "./data/resumes"
	}
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolve base dir: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("create base dir: %w", err)
	}
	if signingSecret == "" {
		signingSecret = "internpilot-local-storage-default"
	}
	return &LocalObjectStorage{
		baseDir:       abs,
		signingSecret: []byte(signingSecret),
	}, nil
}

func (l *LocalObjectStorage) resolveKey(key string) (string, error) {
	clean := filepath.Clean(strings.TrimPrefix(strings.TrimSpace(key), "/"))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("%w: invalid object key", domain.ErrInvalidInput)
	}
	full := filepath.Join(l.baseDir, clean)
	rel, err := filepath.Rel(l.baseDir, full)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("%w: object key escapes storage root", domain.ErrInvalidInput)
	}
	return full, nil
}

func (l *LocalObjectStorage) PutObject(_ context.Context, key string, _ string, data []byte) error {
	full, err := l.resolveKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		return fmt.Errorf("create object parent dir: %w", err)
	}
	if err := os.WriteFile(full, data, 0o600); err != nil {
		return fmt.Errorf("write object: %w", err)
	}
	return nil
}

func (l *LocalObjectStorage) GetObject(_ context.Context, key string) ([]byte, error) {
	full, err := l.resolveKey(key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("read object: %w", err)
	}
	return data, nil
}

func (l *LocalObjectStorage) DeleteObject(_ context.Context, key string) error {
	full, err := l.resolveKey(key)
	if err != nil {
		return err
	}
	err = os.Remove(full)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

func (l *LocalObjectStorage) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	if _, err := l.resolveKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	exp := time.Now().UTC().Add(ttl).Unix()
	mac := hmac.New(sha256.New, l.signingSecret)
	mac.Write([]byte(key + "|" + strconv.FormatInt(exp, 10)))
	sig := hex.EncodeToString(mac.Sum(nil))
	q := url.Values{}
	q.Set("key", key)
	q.Set("expires", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	return "/api/v1/resumes/object?" + q.Encode(), nil
}
