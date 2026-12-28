package sandboxd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

// downloadPinnedAsset downloads one reviewed asset into dstPath with a hard byte bound and
// measured progress, then validates exact length (when pinned) and SHA-256 before returning.
func downloadPinnedAsset(ctx context.Context, client *http.Client, pin pinnedAsset, dstPath string, maxBytes int64) error {
	if client == nil {
		client = newToolchainHTTPClient(5 * time.Minute)
	}
	if len(pin.SHA256) != 64 || !validSHA256Hex(pin.SHA256) {
		return fmt.Errorf("%w: malformed SHA-256 pin for %s", ErrInvalidChecksumManifest, pin.Name)
	}
	if err := isAllowedToolchainURL(pin.URL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pin.URL, nil)
	if err != nil {
		return fmt.Errorf("%w: create download request: %v", ErrToolchainDownload, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainEgress, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d downloading %s", ErrToolchainDownload, resp.StatusCode, pin.Name)
	}
	total := resp.ContentLength
	if total <= 0 && pin.Size > 0 {
		total = pin.Size
	}
	if maxBytes <= 0 {
		maxBytes = 1 << 30
	}
	if total > maxBytes {
		return fmt.Errorf("%w: %s exceeds size bound (%d > %d)", ErrToolchainDownloadTooLarge, pin.Name, total, maxBytes)
	}
	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	body := io.Reader(resp.Body)
	if total > 0 {
		body = &progressReader{r: resp.Body, ctx: ctx, total: total}
	}
	n, copyErr := io.Copy(f, io.LimitReader(body, maxBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("%w: save %s: %v", ErrToolchainDownload, pin.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("%w: close %s: %v", ErrToolchainStateWrite, pin.Name, closeErr)
	}
	if n > maxBytes {
		return fmt.Errorf("%w: %s exceeded size bound of %d bytes", ErrToolchainDownloadTooLarge, pin.Name, maxBytes)
	}
	if total > 0 && n != total {
		return fmt.Errorf("%w: %s download truncated (%d of %d bytes)", ErrToolchainDownload, pin.Name, n, total)
	}
	if pin.Size > 0 && n != pin.Size {
		return fmt.Errorf("%w: %s size mismatch (%d bytes, expected %d)", ErrToolchainDownload, pin.Name, n, pin.Size)
	}
	dependency.ReportProgress(ctx, n, total)
	if err := verifyFileSHA256(dstPath, pin.SHA256); err != nil {
		return err
	}
	return nil
}

func scratchTempFile(s *ToolchainStore, pattern string) (*os.File, error) {
	scratch := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	f, err := os.CreateTemp(scratch, pattern)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	return f, nil
}
