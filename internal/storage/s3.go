package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
)

// S3Config configures S3 / MinIO compatible private object storage.
type S3Config struct {
	Endpoint  string
	Bucket    string
	AccessKey string
	SecretKey string
	Region    string
	UseSSL    bool
}

// S3ObjectStorage implements domain.ObjectStorage against MinIO or AWS S3 via AWS SigV4.
type S3ObjectStorage struct {
	endpoint  *url.URL
	bucket    string
	accessKey string
	secretKey string
	region    string
	client    *http.Client
}

var _ domain.ObjectStorage = (*S3ObjectStorage)(nil)

// NewS3ObjectStorage constructs an S3ObjectStorage client.
func NewS3ObjectStorage(cfg S3Config) (*S3ObjectStorage, error) {
	ep := strings.TrimSpace(cfg.Endpoint)
	if ep == "" {
		return nil, fmt.Errorf("%w: S3_ENDPOINT is required", domain.ErrInvalidInput)
	}
	if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
		if cfg.UseSSL {
			ep = "https://" + ep
		} else {
			ep = "http://" + ep
		}
	}
	parsed, err := url.Parse(strings.TrimRight(ep, "/"))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid S3_ENDPOINT: %v", domain.ErrInvalidInput, err)
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, fmt.Errorf("%w: S3_BUCKET is required", domain.ErrInvalidInput)
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("%w: S3_ACCESS_KEY and S3_SECRET_KEY are required", domain.ErrInvalidInput)
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}
	return &S3ObjectStorage{
		endpoint:  parsed,
		bucket:    bucket,
		accessKey: cfg.AccessKey,
		secretKey: cfg.SecretKey,
		region:    region,
		client:    &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (s *S3ObjectStorage) objectURL(key string) (string, string, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(key), "/")
	if clean == "" || strings.Contains(clean, "..") {
		return "", "", fmt.Errorf("%w: invalid object key", domain.ErrInvalidInput)
	}
	path := "/" + s.bucket + "/" + clean
	return s.endpoint.String() + path, path, nil
}

func (s *S3ObjectStorage) PutObject(ctx context.Context, key string, contentType string, data []byte) error {
	targetURL, canonicalURI, err := s.objectURL(key)
	if err != nil {
		return err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	resp, body, err := s.doSignedRequest(ctx, http.MethodPut, targetURL, canonicalURI, contentType, data)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound && bytes.Contains(body, []byte("NoSuchBucket")) {
		// Create private bucket on first upload in dev MinIO environments.
		if err := s.ensureBucket(ctx); err != nil {
			return err
		}
		resp, body, err = s.doSignedRequest(ctx, http.MethodPut, targetURL, canonicalURI, contentType, data)
		if err != nil {
			return err
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("s3 put object failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (s *S3ObjectStorage) ensureBucket(ctx context.Context) error {
	canonicalURI := "/" + s.bucket
	targetURL := s.endpoint.String() + canonicalURI
	resp, body, err := s.doSignedRequest(ctx, http.MethodPut, targetURL, canonicalURI, "", nil)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 || resp.StatusCode == http.StatusConflict {
		return nil
	}
	return fmt.Errorf("s3 create bucket failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func (s *S3ObjectStorage) GetObject(ctx context.Context, key string) ([]byte, error) {
	targetURL, canonicalURI, err := s.objectURL(key)
	if err != nil {
		return nil, err
	}
	resp, body, err := s.doSignedRequest(ctx, http.MethodGet, targetURL, canonicalURI, "", nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, domain.ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 get object failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func (s *S3ObjectStorage) DeleteObject(ctx context.Context, key string) error {
	targetURL, canonicalURI, err := s.objectURL(key)
	if err != nil {
		return err
	}
	resp, body, err := s.doSignedRequest(ctx, http.MethodDelete, targetURL, canonicalURI, "", nil)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	return fmt.Errorf("s3 delete object failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func (s *S3ObjectStorage) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	_, canonicalURI, err := s.objectURL(key)
	if err != nil {
		return "", err
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	expSec := int64(ttl.Seconds())
	if expSec <= 0 {
		expSec = 300
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)

	params := url.Values{}
	params.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	params.Set("X-Amz-Credential", s.accessKey+"/"+credentialScope)
	params.Set("X-Amz-Date", amzDate)
	params.Set("X-Amz-Expires", strconv.FormatInt(expSec, 10))
	params.Set("X-Amz-SignedHeaders", "host")

	canonicalQS := canonicalQueryString(params)
	canonicalHeaders := "host:" + s.endpoint.Host + "\n"
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		canonicalURI,
		canonicalQS,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigningKey(s.secretKey, dateStamp, s.region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
	return s.endpoint.String() + canonicalURI + "?" + canonicalQS + "&X-Amz-Signature=" + signature, nil
}

func (s *S3ObjectStorage) doSignedRequest(ctx context.Context, method, targetURL, canonicalURI, contentType string, payload []byte) (*http.Response, []byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, nil, fmt.Errorf("build s3 request: %w", err)
	}

	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(payload)

	req.Header.Set("Host", s.endpoint.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	canonicalHeaders := "host:" + s.endpoint.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigningKey(s.secretKey, dateStamp, s.region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, credentialScope, signedHeaders, signature)
	req.Header.Set("Authorization", authHeader)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("execute s3 request: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return resp, nil, fmt.Errorf("read s3 response: %w", err)
	}
	return resp, respBody, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func canonicalQueryString(v url.Values) string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v.Get(k)))
	}
	return strings.Join(parts, "&")
}
