package service

import (
	"context"
	"errors"
	"testing"
)

func TestOpenStreamBlocksPrivateAndLoopbackTargetsByDefault(t *testing.T) {
	s := NewUploadService(nil, nil, nil, "", "")
	for _, u := range []string{
		"http://127.0.0.1:8080/internal.mp4",
		"http://[::1]:8080/internal.mp4",
		"http://localhost:9000/internal.mp4",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/secret.mp4",
		"http://192.168.1.1/admin",
		"http://172.16.0.1/internal",
		"http://100.64.1.1/cgnat",
		"http://user:pass@example.com/file.mp4",
	} {
		rc, err := s.OpenStream(context.Background(), u)
		if rc != nil {
			rc.Close()
		}
		if !errors.Is(err, ErrUnsafeStreamTarget) {
			t.Fatalf("expected ErrUnsafeStreamTarget for %s, got %v", u, err)
		}
	}
	rc, err := s.OpenStream(context.Background(), "ftp://example.com/file.mp4")
	if rc != nil {
		rc.Close()
		t.Fatal("non-http scheme must not be proxied as remote URL")
	}
	if err == nil {
		t.Fatal("expected error for non-http scheme without storage backend")
	}
}

func TestOpenStreamAllowlistPermitsTrustedLoopback(t *testing.T) {
	s := NewUploadService(nil, nil, nil, "", "").WithStreamAllowedHosts("127.0.0.1:8080")
	if !s.isAllowedStreamHost("127.0.0.1") {
		t.Fatal("expected 127.0.0.1 to be allowed after stripping port")
	}
}
