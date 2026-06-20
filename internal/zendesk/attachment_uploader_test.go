package zendesk

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGCSAttachmentUploader_UploadAttachment(t *testing.T) {
	var receivedBody []byte
	var receivedContentType string
	var receivedPath string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path + "?" + r.URL.RawQuery
		receivedContentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		receivedBody = body
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"name":"test-key"}`))
	}))
	defer server.Close()

	uploader := &GCSAttachmentUploader{
		bucketName: "test-bucket",
		httpClient: server.Client(),
	}
	// Override the GCS URL by using the test server — we need to patch the method.
	// Instead, test through a helper that constructs the URL.
	// For unit testing, we verify the interface contract with a mock.

	// Direct test of the struct with a custom httpClient pointing to our server.
	// We'll use a transport that rewrites requests to our test server.
	uploader.httpClient = &http.Client{
		Transport: &rewriteTransport{
			base:   http.DefaultTransport,
			target: server.URL,
		},
	}

	url, err := uploader.UploadAttachment(context.Background(), "zendesk/tickets/1/att.pdf", []byte("hello"), "application/pdf")
	if err != nil {
		t.Fatalf("UploadAttachment() error = %v", err)
	}

	if url != "https://storage.googleapis.com/test-bucket/zendesk/tickets/1/att.pdf" {
		t.Errorf("UploadAttachment() url = %q, want public GCS URL", url)
	}

	if string(receivedBody) != "hello" {
		t.Errorf("server received body = %q, want %q", receivedBody, "hello")
	}

	if receivedContentType != "application/pdf" {
		t.Errorf("server received content-type = %q, want %q", receivedContentType, "application/pdf")
	}

	if !strings.Contains(receivedPath, "name=zendesk/tickets/1/att.pdf") {
		t.Errorf("server received path = %q, want name param", receivedPath)
	}
}

func TestGCSAttachmentUploader_UploadAttachment_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
	}))
	defer server.Close()

	uploader := &GCSAttachmentUploader{
		bucketName: "test-bucket",
		httpClient: &http.Client{
			Transport: &rewriteTransport{base: http.DefaultTransport, target: server.URL},
		},
	}

	_, err := uploader.UploadAttachment(context.Background(), "key", []byte("data"), "text/plain")
	if err == nil {
		t.Fatal("UploadAttachment() expected error for 403 response")
	}
	if !strings.Contains(err.Error(), "403") {
		t.Errorf("error = %q, want to contain '403'", err)
	}
}

func TestGCSAttachmentUploader_Exists_True(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"name":"key"}`))
	}))
	defer server.Close()

	uploader := &GCSAttachmentUploader{
		bucketName: "test-bucket",
		httpClient: &http.Client{
			Transport: &rewriteTransport{base: http.DefaultTransport, target: server.URL},
		},
	}

	exists, err := uploader.Exists(context.Background(), "some/key")
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if !exists {
		t.Error("Exists() = false, want true")
	}
}

func TestGCSAttachmentUploader_Exists_False(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	uploader := &GCSAttachmentUploader{
		bucketName: "test-bucket",
		httpClient: &http.Client{
			Transport: &rewriteTransport{base: http.DefaultTransport, target: server.URL},
		},
	}

	exists, err := uploader.Exists(context.Background(), "missing/key")
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if exists {
		t.Error("Exists() = true, want false")
	}
}

func TestGCSAttachmentUploader_Exists_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	uploader := &GCSAttachmentUploader{
		bucketName: "test-bucket",
		httpClient: &http.Client{
			Transport: &rewriteTransport{base: http.DefaultTransport, target: server.URL},
		},
	}

	_, err := uploader.Exists(context.Background(), "bad/key")
	if err == nil {
		t.Fatal("Exists() expected error for 500 response")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error = %q, want to contain '500'", err)
	}
}

// rewriteTransport rewrites all request URLs to point to the test server.
type rewriteTransport struct {
	base   http.RoundTripper
	target string
}

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = "http"
	// Parse target to get host
	parts := strings.TrimPrefix(t.target, "http://")
	req.URL.Host = parts
	return t.base.RoundTrip(req)
}
