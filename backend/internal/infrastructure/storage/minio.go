package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type MinioStorage struct {
	client *minio.Client
}

func NewMinioStorage(ctx context.Context, cfg config.StorageConfig) (*MinioStorage, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure: cfg.UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("create minio client: %w", err)
	}

	s := &MinioStorage{client: client}
	if err := s.EnsureBuckets(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *MinioStorage) EnsureBuckets(ctx context.Context) error {
	buckets := []string{
		string(domain.MediaBucketRetailPoints),
		string(domain.MediaBucketProducts),
		string(domain.MediaBucketVisits),
		string(domain.MediaBucketDocuments),
		string(domain.MediaBucketAvatars),
	}
	for _, b := range buckets {
		exists, err := s.client.BucketExists(ctx, b)
		if err != nil {
			return fmt.Errorf("check bucket %s: %w", b, err)
		}
		if !exists {
			if err := s.client.MakeBucket(ctx, b, minio.MakeBucketOptions{}); err != nil {
				return fmt.Errorf("make bucket %s: %w", b, err)
			}
		}
	}
	return nil
}

func (s *MinioStorage) Upload(ctx context.Context, bucket, objectName string, data []byte, contentType, filename string) (string, error) {
	opts := minio.PutObjectOptions{ContentType: contentType}
	if filename != "" {
		opts.UserMetadata = map[string]string{
			"Original-Name": url.QueryEscape(filename),
		}
	}
	_, err := s.client.PutObject(ctx, bucket, objectName, bytes.NewReader(data), int64(len(data)), opts)
	if err != nil {
		return "", fmt.Errorf("put object: %w", err)
	}
	return objectName, nil
}

func (s *MinioStorage) Download(ctx context.Context, bucket, objectName string) ([]byte, string, error) {
	obj, err := s.client.GetObject(ctx, bucket, objectName, minio.GetObjectOptions{})
	if err != nil {
		return nil, "", fmt.Errorf("get object: %w", err)
	}
	defer obj.Close()

	info, err := obj.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("stat object: %w", err)
	}

	data, err := io.ReadAll(obj)
	if err != nil {
		return nil, "", fmt.Errorf("read object: %w", err)
	}

	var filename string
	if raw, ok := info.UserMetadata["Original-Name"]; ok {
		if unescaped, err := url.QueryUnescape(raw); err == nil {
			filename = unescaped
		}
	}
	return data, filename, nil
}

func (s *MinioStorage) Delete(ctx context.Context, bucket, objectName string) error {
	if err := s.client.RemoveObject(ctx, bucket, objectName, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove object: %w", err)
	}
	return nil
}

func (s *MinioStorage) PresignedURL(ctx context.Context, bucket, objectName string, expiry time.Duration) (string, error) {
	u, err := s.client.PresignedGetObject(ctx, bucket, objectName, expiry, nil)
	if err != nil {
		return "", fmt.Errorf("presign object: %w", err)
	}
	return u.String(), nil
}
