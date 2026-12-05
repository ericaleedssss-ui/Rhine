package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A failed account write preserves the old jobs and their claim for the same account.
func TestLegacyUploadRetry(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "upload-queue.json")
	target := filepath.Join(dir, "upload-queue-42.json")
	data := []byte(`{"queue":[{"path":"song.mp3"}]}`)
	if err := os.WriteFile(old, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target+".part", 0700); err != nil {
		t.Fatal(err)
	}
	if err := migrateOldUploadQueue(old, target, 42); err == nil {
		t.Fatal("migration unexpectedly succeeded")
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != string(data) {
		t.Fatalf("legacy file changed: %q, %v", got, err)
	}
	if err := os.Remove(target + ".part"); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := migrateOldUploadQueue(old, target, 42); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != string(data) {
		t.Fatalf("new account queue: %q, %v", got, err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old queue still exists: %v", err)
	}
}
