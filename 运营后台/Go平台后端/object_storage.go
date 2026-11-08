package main

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type openedStoredObject struct {
	Reader       io.ReadCloser
	Size         int64
	LastModified time.Time
	ContentType  string
}

type fileStorage interface {
	ProviderName() string
	PutObject(ctx context.Context, objectKey, contentType string, reader io.Reader, size int64) (string, error)
	OpenObject(ctx context.Context, storagePath string) (*openedStoredObject, error)
	// DeleteObject 删除已存储对象：删除用户/附件时同步清理物理文件，避免遗留孤儿数据。
	// 对象不存在视为删除成功（幂等）。
	DeleteObject(ctx context.Context, storagePath string) error
}

type localFileStorage struct {
	root string
}

func (s *localFileStorage) ProviderName() string {
	return "local_fs"
}

func (s *localFileStorage) PutObject(_ context.Context, objectKey, _ string, reader io.Reader, _ int64) (string, error) {
	fullPath := filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(objectKey, "/")))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return "", err
	}
	dst, err := os.Create(fullPath)
	if err != nil {
		return "", err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, reader); err != nil {
		return "", err
	}
	return fullPath, nil
}

func (s *localFileStorage) OpenObject(_ context.Context, storagePath string) (*openedStoredObject, error) {
	path := storagePath
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(path, "/")))
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &openedStoredObject{
		Reader:       file,
		Size:         info.Size(),
		LastModified: info.ModTime(),
	}, nil
}

type minioFileStorage struct {
	client *minio.Client
	bucket string
}

// DeleteObject 删除本地磁盘上的存储对象（对象已不存在时返回 nil）
func (s *localFileStorage) DeleteObject(_ context.Context, storagePath string) error {
	path := storagePath
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(path, "/")))
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *minioFileStorage) ProviderName() string {
	return "minio"
}

func (s *minioFileStorage) PutObject(ctx context.Context, objectKey, contentType string, reader io.Reader, size int64) (string, error) {
	opts := minio.PutObjectOptions{ContentType: contentType}
	if _, err := s.client.PutObject(ctx, s.bucket, strings.TrimPrefix(objectKey, "/"), reader, size, opts); err != nil {
		return "", err
	}
	return strings.TrimPrefix(objectKey, "/"), nil
}

func (s *minioFileStorage) OpenObject(ctx context.Context, storagePath string) (*openedStoredObject, error) {
	key := strings.TrimPrefix(storagePath, "/")
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	stat, err := object.Stat()
	if err != nil {
		object.Close()
		return nil, err
	}
	return &openedStoredObject{
		Reader:       object,
		Size:         stat.Size,
		LastModified: stat.LastModified,
		ContentType:  stat.ContentType,
	}, nil
}

// DeleteObject 删除 MinIO 对象（对象已不存在时视为成功）
func (s *minioFileStorage) DeleteObject(ctx context.Context, storagePath string) error {
	key := strings.TrimPrefix(storagePath, "/")
	if key == "" {
		return nil
	}
	err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	if err != nil && !strings.Contains(err.Error(), "The specified key does not exist") {
		return err
	}
	return nil
}

// PresignedURL 生成 MinIO 对象的预签名访问 URL（用于第三方 API 回调下载）
func (s *minioFileStorage) PresignedURL(ctx context.Context, storagePath string, expiry time.Duration) (string, error) {
	key := strings.TrimPrefix(storagePath, "/")
	u, err := s.client.PresignedGetObject(ctx, s.bucket, key, expiry, url.Values{})
	if err != nil {
		return "", fmt.Errorf("presigned url: %w", err)
	}
	return u.String(), nil
}

func newFileStorageFromEnv() (fileStorage, error) {
	endpoint := strings.TrimSpace(envOr("MINIO_ENDPOINT", ""))
	if endpoint == "" {
		return &localFileStorage{root: filepath.Clean(envOr("UPLOAD_ROOT", "../data/uploads"))}, nil
	}

	accessKey := strings.TrimSpace(envOr("MINIO_ACCESS_KEY", ""))
	secretKey := strings.TrimSpace(envOr("MINIO_SECRET_KEY", ""))
	bucket := strings.TrimSpace(envOr("MINIO_BUCKET", "datanexus-files"))
	if accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("minio env is incomplete")
	}

	secure := strings.EqualFold(envOr("MINIO_USE_SSL", "false"), "true")
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: secure,
	})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, err
	}
	if !exists {
		if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, err
		}
	}

	return &minioFileStorage{
		client: client,
		bucket: bucket,
	}, nil
}
