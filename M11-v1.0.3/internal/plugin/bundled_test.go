package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBundledNetEaseVerifyAndLoad(t *testing.T) {
	zipBytes, err := os.ReadFile(filepath.Join("..", "app", "bundled", "netease.zip"))
	if err != nil {
		t.Fatalf("read bundled netease.zip: %v", err)
	}
	sigBytes, err := os.ReadFile(filepath.Join("..", "app", "bundled", "netease.sig"))
	if err != nil {
		t.Fatalf("read bundled netease.sig: %v", err)
	}

	b := Bundled{
		Repo: NetEaseRepo,
		Zip:  zipBytes,
		Sig:  sigBytes,
	}

	dir := t.TempDir()
	dataDir := t.TempDir()

	// 1. Settle with add=true verifies Ed25519 signature, unpacks, and installs.
	if err := b.Settle(dir, true); err != nil {
		t.Fatalf("Bundled.Settle(add=true): %v", err)
	}

	// 2. Load the unpacked plugin against hostVersion (1.5.5) with zero errors.
	p, err := Load(filepath.Join(dir, "netease"), dataDir, Host{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer p.Close()

	info := p.Info()
	if !p.official {
		t.Fatalf("expected bundled netease plugin to be official=true")
	}
	if info.Version == "" {
		t.Fatalf("expected non-empty plugin version")
	}
	t.Logf("Verified bundled plugin: id=%s name=%s version=%s official=%v", info.ID, info.Name, info.Version, p.official)

	// 3. Removing the plugin and calling Settle(add=false) must not reinstall it.
	p.Close()
	if err := os.RemoveAll(filepath.Join(dir, "netease")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := b.Settle(dir, false); err != nil {
		t.Fatalf("Bundled.Settle(add=false): %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "netease")); !os.IsNotExist(err) {
		t.Fatalf("expected Settle(add=false) not to reinstall removed plugin")
	}
}
