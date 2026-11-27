// Package download fetches an archive to disk with retries and progress
// reporting.
package download

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// ProgressFunc reports bytes written so far out of a possibly-unknown total.
type ProgressFunc func(written, total int64)

// Download fetches the first URL that succeeds into dest, retrying each URL up
// to three times. expect, when positive, is enforced as the final byte count.
func Download(ctx context.Context, urls []string, dest string, expect int64, onProgress ProgressFunc) error {
	var lastErr error
	for _, u := range urls {
		for attempt := 0; attempt < 3; attempt++ {
			if err := fetch(ctx, u, dest, expect, onProgress); err == nil {
				return nil
			} else {
				lastErr = err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}
	return lastErr
}

func fetch(ctx context.Context, url, dest string, expect int64, onProgress ProgressFunc) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http %s", resp.Status)
	}
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "application/json") {
		return fmt.Errorf("unexpected json response from %s", url)
	}

	total := resp.ContentLength
	if total <= 0 {
		total = expect
	}

	file, err := os.Create(dest)
	if err != nil {
		return err
	}

	written, copyErr := copyWithProgress(file, resp.Body, total, onProgress)
	closeErr := file.Close()
	if copyErr != nil {
		os.Remove(dest)
		return copyErr
	}
	if closeErr != nil {
		os.Remove(dest)
		return closeErr
	}
	if expect > 0 && written != expect {
		os.Remove(dest)
		return fmt.Errorf("size mismatch: got %d bytes, want %d", written, expect)
	}
	return nil
}

func copyWithProgress(dst io.Writer, src io.Reader, total int64, onProgress ProgressFunc) (int64, error) {
	buf := make([]byte, 256*1024)
	var written int64
	lastReport := time.Time{}

	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				return written, writeErr
			}
			written += int64(n)
			if onProgress != nil && (time.Since(lastReport) > 100*time.Millisecond || total > 0 && written == total) {
				onProgress(written, total)
				lastReport = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return written, readErr
		}
	}
	if onProgress != nil {
		onProgress(written, total)
	}
	return written, nil
}
