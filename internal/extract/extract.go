// Package extract unpacks zip archives into a target directory.
package extract

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
)

// Archive extracts the zip at zipPath into dest, overwriting existing files.
//
// Writes go through an os.Root, so no entry can escape dest: absolute paths,
// ".." elements, Windows device names and symbolic links that point outside the
// target are all rejected.
func Archive(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, f := range r.File {
		if err := extractFile(root, f); err != nil {
			return err
		}
	}
	return nil
}

// Validate reports whether path is a readable zip archive.
func Validate(path string) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	return r.Close()
}

func extractFile(root *os.Root, f *zip.File) error {
	// Normalize the archive's slash-separated name; "." is the root directory
	// entry that some archivers emit.
	name := path.Clean(f.Name)
	if name == "." {
		return nil
	}
	// Localize rejects non-local paths (absolute, ".."), names the host OS
	// cannot represent, and Windows reserved names such as NUL.
	rel, err := filepath.Localize(name)
	if err != nil {
		return fmt.Errorf("unsafe path in archive: %q", f.Name)
	}

	if f.FileInfo().IsDir() {
		return root.MkdirAll(rel, 0o755)
	}
	if f.Mode()&os.ModeSymlink != 0 {
		// Creating symlinks from an untrusted archive is unsafe.
		return nil
	}
	if dir := filepath.Dir(rel); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	mode := f.Mode().Perm() | 0o600
	out, err := root.OpenFile(rel, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
