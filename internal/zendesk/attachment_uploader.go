package zendesk

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"golang.org/x/oauth2/google"
)

const defaultGCSUploadTimeout = 5 * time.Minute

// AttachmentUploader uploads attachment data to object storage.
type AttachmentUploader interface {
	// UploadAttachment uploads data under the given key, returning the public URL.
	UploadAttachment(ctx context.Context, key string, data []byte, contentType string) (string, error)
	// Exists checks whether an object already exists at the given key.
	Exists(ctx context.Context, key string) (bool, error)
}

// GCSAttachmentUploader uploads attachments to Google Cloud Storage.
type GCSAttachmentUploader struct {
	bucketName string
	httpClient *http.Client
}

// NewGCSAttachmentUploader creates a new GCS-backed attachment uploader.
// It uses Application Default Credentials for authentication.
func NewGCSAttachmentUploader(ctx context.Context, bucketName string) (*GCSAttachmentUploader, error) {
	httpClient, err := google.DefaultClient(ctx, "https://www.googleapis.com/auth/devstorage.read_write")
	if err != nil {
		return nil, fmt.Errorf("creating GCS client: %w", err)
	}

	return &GCSAttachmentUploader{
		bucketName: bucketName,
		httpClient: httpClient,
	}, nil
}

// UploadAttachment uploads data to GCS and returns the public URL.
func (u *GCSAttachmentUploader) UploadAttachment(ctx context.Context, key string, data []byte, contentType string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultGCSUploadTimeout)
	defer cancel()

	uploadURL := fmt.Sprintf(
		"https://storage.googleapis.com/upload/storage/v1/b/%s/o?uploadType=media&name=%s",
		u.bucketName, key,
	)

	req, err := http.NewRequestWithContext(ctx, "POST", uploadURL, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("creating upload request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := u.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("uploading to GCS: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("GCS upload error %d: %s", resp.StatusCode, string(body))
	}

	publicURL := fmt.Sprintf("https://storage.googleapis.com/%s/%s", u.bucketName, key)
	return publicURL, nil
}

// Exists checks if an object already exists in GCS using a metadata HEAD request.
func (u *GCSAttachmentUploader) Exists(ctx context.Context, key string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	metadataURL := fmt.Sprintf(
		"https://storage.googleapis.com/storage/v1/b/%s/o/%s",
		u.bucketName, key,
	)

	req, err := http.NewRequestWithContext(ctx, "GET", metadataURL, nil)
	if err != nil {
		return false, fmt.Errorf("creating exists request: %w", err)
	}

	resp, err := u.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("checking GCS object: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("GCS exists check error %d for key %s", resp.StatusCode, key)
}
