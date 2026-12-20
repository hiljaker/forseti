// Package storage menyediakan object storage S3-compatible untuk raw source.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var (
	ErrNotConfigured = errors.New("storage: not configured")
	ErrNotFound      = errors.New("storage: object not found")
)

func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNotFound) {
		return true
	}
	var response minio.ErrorResponse
	if errors.As(err, &response) && isNotFoundResponse(response) {
		return true
	}
	var responsePtr *minio.ErrorResponse
	if errors.As(err, &responsePtr) && responsePtr != nil && isNotFoundResponse(*responsePtr) {
		return true
	}
	return false
}

func isNotFoundResponse(response minio.ErrorResponse) bool {
	switch response.Code {
	case "NoSuchKey", "NoSuchBucket", "NotFound", "404":
		return true
	}
	return response.StatusCode == 404
}

type Store interface {
	Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	URI(key string) string
}

type S3 struct {
	client *minio.Client
	bucket string
}

func NewS3(endpoint, bucket, region, accessKey, secretKey string) (*S3, error) {
	endpoint = strings.TrimSpace(endpoint)
	bucket = strings.TrimSpace(bucket)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)

	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return &S3{}, nil
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parse S3_ENDPOINT: %w", err)
	}
	if parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("S3_ENDPOINT must be an http or https URL")
	}

	client, err := minio.New(parsed.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: parsed.Scheme == "https",
		Region: strings.TrimSpace(region),
	})
	if err != nil {
		return nil, fmt.Errorf("create S3 client: %w", err)
	}

	return &S3{client: client, bucket: bucket}, nil
}

func (s *S3) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	if s == nil || s.client == nil {
		return ErrNotConfigured
	}
	_, err := s.client.PutObject(ctx, s.bucket, key, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return fmt.Errorf("put object: %w", err)
	}
	return nil
}

func (s *S3) URI(key string) string {
	if s == nil || s.bucket == "" {
		return key
	}
	return "s3://" + s.bucket + "/" + key
}

func (s *S3) PresignPut(ctx context.Context, key string, expires time.Duration) (string, error) {
	if s == nil || s.client == nil {
		return "", ErrNotConfigured
	}
	if strings.TrimSpace(key) == "" {
		return "", errors.New("storage: object key is required")
	}
	if expires < time.Second || expires > 7*24*time.Hour {
		return "", errors.New("storage: presign expiry must be between 1 second and 7 days")
	}
	signed, err := s.client.PresignedPutObject(ctx, s.bucket, key, expires)
	if err != nil {
		return "", fmt.Errorf("presign put object: %w", err)
	}
	return signed.String(), nil
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if s == nil || s.client == nil {
		return nil, ErrNotConfigured
	}
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get object: %w", err)
	}
	return object, nil
}
