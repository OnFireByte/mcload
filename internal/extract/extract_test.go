package extract

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestSafePath(t *testing.T) {
	root := filepath.Clean(t.TempDir())

	if _, err := safePath(root, "../escape.txt"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
	if _, err := safePath(root, "/abs.txt"); err == nil {
		t.Fatal("expected absolute path to be rejected")
	}
	got, err := safePath(root, "mods/foo.jar")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := filepath.Join(root, "mods", "foo.jar"); got != want {
		t.Fatalf("safePath = %q, want %q", got, want)
	}
}

func TestArchive(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "pack.zip")

	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	entries := map[string]string{
		"server.properties": "motd=hi\n",
		"mods/example.jar":  "jar-bytes",
	}
	for name, body := range entries {
		w, err := zw.Create(name)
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
	f.Close()

	dest := filepath.Join(dir, "out")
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
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "evil.zip")

	f, _ := os.Create(zipPath)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../escape.txt")
	w.Write([]byte("nope"))
	zw.Close()
	f.Close()

	if err := Archive(zipPath, filepath.Join(dir, "out")); err == nil {
		t.Fatal("expected traversal entry to be rejected")
	}
}
