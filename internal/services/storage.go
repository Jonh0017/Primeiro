package services

import (
	"context"
	"fmt"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Storage abstrai o backend de objetos. Em dev usamos MinioStorage; em
// produção a mesma interface pode ser implementada sobre o SDK oficial da
// AWS (S3), já que o MinIO fala o protocolo S3 — nenhum código que consome
// Storage precisa mudar ao trocar a implementação.
type Storage interface {
	// Upload envia o arquivo local filePath para objectKey no bucket.
	Upload(ctx context.Context, objectKey, filePath, contentType string) error
	// PresignedURL gera uma URL temporária de download (expira em `expiry`).
	PresignedURL(ctx context.Context, objectKey string, expiry time.Duration) (string, error)
	// Delete remove o objeto do bucket.
	Delete(ctx context.Context, objectKey string) error
	// Healthy verifica conectividade com o backend de objetos (usado pelo GET /health).
	Healthy(ctx context.Context) error
}

// MinioStorage implementa Storage sobre o SDK minio-go (compatível com S3).
type MinioStorage struct {
	client *minio.Client
	bucket string
}

func NewMinioStorage(ctx context.Context, endpoint, accessKey, secretKey, bucket string, useSSL bool) (*MinioStorage, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: falha ao criar cliente minio: %w", err)
	}

	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("storage: falha ao verificar bucket %q: %w", bucket, err)
	}
	if !exists {
		// Conveniência de dev/MVP: cria o bucket automaticamente se não
		// existir. Em produção (S3 real), o bucket normalmente já existe e
		// é provisionado via IaC — mas MakeBucket é idempotente o
		// suficiente para não causar problema nesse cenário também.
		if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("storage: falha ao criar bucket %q: %w", bucket, err)
		}
	}

	return &MinioStorage{client: client, bucket: bucket}, nil
}

func (s *MinioStorage) Upload(ctx context.Context, objectKey, filePath, contentType string) error {
	_, err := s.client.FPutObject(ctx, s.bucket, objectKey, filePath, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return fmt.Errorf("storage: falha ao enviar %q: %w", objectKey, err)
	}
	return nil
}

func (s *MinioStorage) PresignedURL(ctx context.Context, objectKey string, expiry time.Duration) (string, error) {
	u, err := s.client.PresignedGetObject(ctx, s.bucket, objectKey, expiry, nil)
	if err != nil {
		return "", fmt.Errorf("storage: falha ao gerar url assinada para %q: %w", objectKey, err)
	}
	return u.String(), nil
}

func (s *MinioStorage) Delete(ctx context.Context, objectKey string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, objectKey, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("storage: falha ao remover %q: %w", objectKey, err)
	}
	return nil
}

func (s *MinioStorage) Healthy(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("storage: falha ao checar saúde: %w", err)
	}
	if !exists {
		return fmt.Errorf("storage: bucket %q não existe", s.bucket)
	}
	return nil
}
