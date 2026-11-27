package extract

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeZip(t *testing.T, name string, entries map[string]string) string {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), name)

	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for entry, body := range entries {
		w, err := zw.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func TestArchive(t *testing.T) {
	entries := map[string]string{
		"server.properties": "motd=hi\n",
		"mods/example.jar":  "jar-bytes",
	}
	zipPath := writeZip(t, "pack.zip", entries)

	dest := filepath.Join(t.TempDir(), "out")
	if err := Archive(zipPath, dest); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	for name, want := range entries {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("reading %s: %v", name, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestArchiveRejectsTraversal(t *testing.T) {
	base := t.TempDir()
	zipPath := writeZip(t, "evil.zip", map[string]string{"../escape.txt": "nope"})
	dest := filepath.Join(base, "out")

	if err := Archive(zipPath, dest); err == nil {
		t.Fatal("expected traversal entry to be rejected")
	}
	if _, err := os.Stat(filepath.Join(base, "escape.txt")); err == nil {
		t.Fatal("file escaped the target directory")
	}
}

func TestArchiveRejectsAbsolutePath(t *testing.T) {
	zipPath := writeZip(t, "abs.zip", map[string]string{"/abs.txt": "nope"})
	if err := Archive(zipPath, t.TempDir()); err == nil {
		t.Fatal("expected absolute entry to be rejected")
	}
}

// TestArchiveRejectsSymlinkEscape covers the gap a lexical check misses: the
// target already contains a symlink pointing outside, and an archive entry
// writes through it.
func TestArchiveRejectsSymlinkEscape(t *testing.T) {
	outside := t.TempDir()
	dest := t.TempDir()

	link := filepath.Join(dest, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	zipPath := writeZip(t, "link.zip", map[string]string{"link/evil.txt": "nope"})
	if err := Archive(zipPath, dest); err == nil {
		t.Fatal("expected write through an outward symlink to be rejected")
	}
	if _, err := os.Stat(filepath.Join(outside, "evil.txt")); err == nil {
		t.Fatal("write escaped through the symlink")
	}
}

func TestValidate(t *testing.T) {
	zipPath := writeZip(t, "ok.zip", map[string]string{"a.txt": "a"})
	if err := Validate(zipPath); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	notZip := filepath.Join(t.TempDir(), "not.zip")
	if err := os.WriteFile(notZip, []byte("definitely not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Validate(notZip); err == nil {
		t.Fatal("expected non-zip to fail validation")
	}
}
