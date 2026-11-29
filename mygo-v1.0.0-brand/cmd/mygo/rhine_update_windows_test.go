package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/update"
)

// Run with RHINE_UPDATE_SOURCE and RHINE_UPDATE_PORTABLE pointing to the
// Rhine source and a staged portable build, and RHINE_UPDATE_GO to go.exe.
// An overlay exercises the updater before Rhine creates a window or loads user data.
func TestRhineWindowsUpdate(t *testing.T) {
	source, portable, goExe := os.Getenv("RHINE_UPDATE_SOURCE"), os.Getenv("RHINE_UPDATE_PORTABLE"), os.Getenv("RHINE_UPDATE_GO")
	if source == "" || portable == "" || goExe == "" {
		t.Skip("set RHINE_UPDATE_SOURCE, RHINE_UPDATE_PORTABLE and RHINE_UPDATE_GO")
	}
	work := t.TempDir()
	write := func(path string, contents []byte) {
		t.Helper()
		if err := os.WriteFile(path, contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	serve := filepath.Join(work, "releases")
	if err := os.Mkdir(serve, 0o700); err != nil {
		t.Fatal(err)
	}
	manifestName := update.ManifestName(packedWindowsTarget)
	var mu sync.Mutex
	var requests []string
	var corruptManifest, corruptDelta, corruptArchive bool
	files := http.FileServer(http.Dir(serve))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Path)
		mu.Lock()
		requests = append(requests, name)
		badManifest := corruptManifest && name == manifestName
		badPackage := corruptDelta && strings.HasSuffix(name, ".delta") || corruptArchive && strings.HasSuffix(name, ".tar.gz")
		mu.Unlock()
		switch {
		case badManifest:
			data, err := os.ReadFile(filepath.Join(serve, manifestName))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var m update.Manifest
			if err := json.Unmarshal(data, &m); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			m.Version = "9.0.0"
			_ = json.NewEncoder(w).Encode(m)
		case badPackage:
			f, err := os.Open(filepath.Join(serve, name))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			defer f.Close()
			// Change a byte while keeping the published package size.
			var first [1]byte
			if _, err := io.ReadFull(f, first[:]); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			first[0] ^= 0xff
			_, _ = w.Write(first[:])
			_, _ = io.Copy(w, f)
		default:
			files.ServeHTTP(w, r)
		}
	}))
	defer server.Close()

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(pub)
	t.Setenv("MYGO_UPDATER_PRIVATE_KEY", base64.StdEncoding.EncodeToString(priv))
	fixture := filepath.Join(work, "headless.go")
	write(fixture, []byte(`package main
import (
	"context"
	"fmt"
	"os"
	"time"
	"github.com/egoist/mygo"
)
func init() {
	mygo.App.SetVersion(releaseVersion)
	fmt.Println("version", mygo.App.Version())
	if len(os.Args) == 1 {
		os.Exit(0)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	up, err := mygo.Updater.Check(ctx)
	if err != nil {
		fmt.Println("check:", err)
		os.Exit(2)
	}
	if up == nil {
		fmt.Println("up to date")
		os.Exit(0)
	}
	forward := false
	if err := up.Install(ctx, func(got, total int64) { forward = forward || (got > 0 && total > 0) }); err != nil {
		fmt.Println("install:", err)
		os.Exit(3)
	}
	fmt.Printf("installed %s with progress=%t: %s\n", up.Version, forward, up.Notes)
	os.Exit(0)
}
`))
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(source, "headless_update_overlay.go"): fixture}})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := filepath.Join(work, "overlay.json")
	write(overlayPath, overlay)
	changelog := filepath.Join(work, "CHANGELOG.md")
	write(changelog, []byte("## 1.0.1\n\n- Verified updater test release\n\n## 1.0.0\n\n- Base build\n"))
	inputEntries, err := os.ReadDir(portable)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range inputEntries {
		names = append(names, e.Name())
	}
	const exe = "Rhine-M11.exe"
	const icon = "Rhine-M11.ico"
	build := func(version string) (string, update.Manifest) {
		t.Helper()
		stage := filepath.Join(work, "app-"+version)
		assets := filepath.Join(work, "assets-"+version)
		for _, dir := range []string{stage, assets} {
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range names {
			if name == exe {
				continue
			}
			if err := copyResource(filepath.Join(portable, name), filepath.Join(stage, name)); err != nil {
				t.Fatal(err)
			}
		}
		if version == "1.0.0" && slices.Contains(names, icon) {
			write(filepath.Join(stage, icon), []byte("previous shortcut icon"))
		}
		// Keep each staged payload's own version marker in step with its app.
		var manifest map[string]any
		if err := json.Unmarshal(read(filepath.Join(stage, "manifest.json")), &manifest); err != nil {
			t.Fatal(err)
		}
		manifest["version"] = version
		data, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(stage, "manifest.json"), data)
		c := &Config{Name: "Rhine", Version: version, Updates: &Updates{PublicKey: key, URL: server.URL, TagPrefix: "v", Changelog: changelog}}
		ld := "-s -w -X main.releaseVersion=" + version + stagedUpdateFlags(c)
		cmd := exec.Command(goExe, "build", "-mod=readonly", "-modfile=release.mod", "-trimpath", "-overlay="+overlayPath,
			"-tags=mygo_noinspector", "-ldflags="+ld, "-o", filepath.Join(stage, exe), ".")
		cmd.Dir = source
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", version, err, out)
		}
		paths, err := writeArchiveFrom(c, assets, stage, packedWindowsTarget, names)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if err := copyResource(path, filepath.Join(serve, filepath.Base(path))); err != nil {
				t.Fatal(err)
			}
		}
		var m update.Manifest
		if err := json.Unmarshal(read(filepath.Join(serve, manifestName)), &m); err != nil {
			t.Fatal(err)
		}
		return stage, m
	}
	old, _ := build("1.0.0")
	_, latest := build("1.0.1")
	if len(latest.Deltas) != 1 || latest.Deltas[0].Size >= latest.Size {
		t.Fatalf("expected a smaller delta for the Windows release, got %+v", latest.Deltas)
	}
	delta, full := filepath.Base(latest.Deltas[0].URL), filepath.Base(latest.URL)
	t.Logf("delta %d bytes; full %d bytes", latest.Deltas[0].Size, latest.Size)

	for _, tc := range []struct {
		name             string
		badManifest      bool
		badDelta         bool
		badFull          bool
		wants            []string
		exit, newVersion string
	}{
		{name: "delta", wants: []string{manifestName, delta}, newVersion: "1.0.1"},
		{name: "fallback", badDelta: true, wants: []string{manifestName, delta, full}, newVersion: "1.0.1"},
		{name: "tampered packages", badDelta: true, badFull: true, wants: []string{manifestName, delta, full}, exit: "3", newVersion: "1.0.0"},
		{name: "tampered manifest", badManifest: true, wants: []string{manifestName}, exit: "2", newVersion: "1.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "Rhine-M11")
			if err := copyResource(old, target); err != nil {
				t.Fatal(err)
			}
			profile := t.TempDir()
			cache := t.TempDir()
			shortcuts := t.TempDir()
			for _, dir := range []string{profile, cache} {
				if err := os.Mkdir(filepath.Join(dir, "Rhine-M11"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			sentinels := map[string]string{
				filepath.Join(profile, "Rhine-M11", "settings.json"): "settings",
				filepath.Join(profile, "Rhine-M11", "cookies.json"):  "login data",
				filepath.Join(cache, "Rhine-M11", "cached-audio"):    "cache",
				filepath.Join(target, "Uninstall.exe"):               "installer uninstaller",
				filepath.Join(shortcuts, "Rhine M11.lnk"):            "shortcut pointing to " + filepath.Join(target, exe),
			}
			if !slices.Contains(names, icon) {
				sentinels[filepath.Join(target, icon)] = "shortcut icon"
			}
			for path, value := range sentinels {
				write(path, []byte(value))
			}
			mu.Lock()
			requests = nil
			corruptManifest, corruptDelta, corruptArchive = tc.badManifest, tc.badDelta, tc.badFull
			mu.Unlock()
			run := func(args ...string) (string, error) {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, filepath.Join(target, exe), args...)
				cmd.Dir = target
				cmd.Env = append(os.Environ(), "APPDATA="+profile, "LOCALAPPDATA="+cache)
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			out, err := run("install")
			if tc.exit == "" {
				if err != nil || !strings.Contains(out, "version 1.0.0") ||
					!strings.Contains(out, "installed 1.0.1 with progress=true: - Verified updater test release") {
					t.Fatalf("upgrade: %v\n%s", err, out)
				}
			} else if err == nil || err.Error() != "exit status "+tc.exit || !strings.Contains(out, "not signed with the app's key") {
				t.Fatalf("tampering should be rejected: %v\n%s", err, out)
			}
			mu.Lock()
			got := slices.Clone(requests)
			mu.Unlock()
			if !slices.Equal(got, tc.wants) {
				t.Fatalf("downloaded %q, expected %q", got, tc.wants)
			}
			out, err = run()
			if err != nil || strings.TrimSpace(out) != "version "+tc.newVersion {
				t.Fatalf("relaunch at the same path: %v\n%s", err, out)
			}
			if slices.Contains(names, icon) {
				want := read(filepath.Join(work, "app-"+tc.newVersion, icon))
				if !slices.Equal(read(filepath.Join(target, icon)), want) {
					t.Errorf("shortcut icon differs from version %s", tc.newVersion)
				}
			}
			for path, value := range sentinels {
				if got := string(read(path)); got != value {
					t.Errorf("%s was changed by the upgrade", path)
				}
			}
		})
	}
}
