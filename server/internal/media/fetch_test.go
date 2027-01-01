package media

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weaveclip/server/internal/storage"
)

func TestFetchObject_ReadsSignedLocalDiskWithoutHTTP(t *testing.T) {
	store, err := storage.NewLocalDiskStorage(t.TempDir(), "http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	store.SetSignKey("fetch-test-secret")
	if err := store.Put(context.Background(), "projects/1/clip.bin", strings.NewReader("payload"), 7, "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
	path, cleanup, err := FetchObject(context.Background(), store, "projects/1/clip.bin", 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "payload" {
		t.Fatalf("got %q", got)
	}
	if filepath.Ext(path) != ".bin" {
		t.Fatalf("expected temp file to keep extension, got %s", path)
	}
}

func TestFetchObject_RejectsOversize(t *testing.T) {
	store, err := storage.NewLocalDiskStorage(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), "big.bin", strings.NewReader("abcdef"), 6, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := FetchObject(context.Background(), store, "big.bin", 3); err == nil {
		t.Fatal("expected size limit error")
	}
}
