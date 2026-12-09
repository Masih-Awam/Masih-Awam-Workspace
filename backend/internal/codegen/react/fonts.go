package react

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

const (
	fontUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	maxFontBytes  = 4 << 20
	maxCSSBytes   = 512 << 10
)

var fontURLPattern = regexp.MustCompile(`url\((['"]?)(https://[^)'"\s]+)(['"]?)\)`)

func hashKey(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:12])
}

func fetchWithCache(ctx context.Context, client *http.Client, cacheDir, url, ext string, maxBytes int64) ([]byte, error) {
	key := hashKey(url) + ext
	if cacheDir != "" {
		if b, err := os.ReadFile(filepath.Join(cacheDir, key)); err == nil && len(b) > 0 {
			return b, nil
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fontUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: status %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("fetch %s: exceeds max size", url)
	}
	if cacheDir != "" {
		if err := os.MkdirAll(cacheDir, 0o750); err == nil {
			_ = os.WriteFile(filepath.Join(cacheDir, key), data, 0o640)
		}
	}
	return data, nil
}

func fontExtFromURL(rawURL string) string {
	ext := strings.ToLower(path.Ext(strings.Split(rawURL, "?")[0]))
	switch ext {
	case ".woff2", ".woff", ".ttf", ".otf":
		return ext
	default:
		return ".woff2"
	}
}

// BundleFonts downloads Google Fonts stylesheets and font binaries into public/assets/fonts/ (with optional disk cache)
// and generates @font-face rules for user-uploaded font assets so generated apps render fonts offline.
func BundleFonts(ctx context.Context, cacheDir string, proj *ir.IRProject, client *http.Client) []toolchain.File {
	if proj == nil {
		return nil
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}

	var cssParts []string
	var files []toolchain.File
	seenFontFiles := map[string]bool{}
	remainingSheets := make([]string, 0, len(proj.FontStylesheets))

	for _, sheetURL := range proj.FontStylesheets {
		cssBytes, err := fetchWithCache(ctx, client, cacheDir, sheetURL, ".css", maxCSSBytes)
		if err != nil {
			remainingSheets = append(remainingSheets, sheetURL)
			continue
		}
		cssText := string(cssBytes)
		failedFont := false
		rewritten := fontURLPattern.ReplaceAllStringFunc(cssText, func(match string) string {
			sub := fontURLPattern.FindStringSubmatch(match)
			if len(sub) < 3 {
				return match
			}
			fontURL := sub[2]
			ext := fontExtFromURL(fontURL)
			fontBytes, fErr := fetchWithCache(ctx, client, cacheDir, fontURL, ext, maxFontBytes)
			if fErr != nil {
				failedFont = true
				return match
			}
			localName := hashKey(fontURL) + ext
			localPath := "public/assets/fonts/" + localName
			if !seenFontFiles[localPath] {
				seenFontFiles[localPath] = true
				files = append(files, toolchain.File{
					Path:     localPath,
					Content:  base64.StdEncoding.EncodeToString(fontBytes),
					Encoding: "base64",
				})
			}
			return "url(./fonts/" + localName + ")"
		})
		if failedFont {
			remainingSheets = append(remainingSheets, sheetURL)
			continue
		}
		cssParts = append(cssParts, rewritten)
	}

	for _, asset := range proj.Assets {
		if asset.Kind != "font" || len(asset.Data) == 0 || asset.FileName == "" {
			continue
		}
		family := strings.TrimSpace(asset.Name)
		if family == "" {
			family = strings.TrimSuffix(asset.FileName, path.Ext(asset.FileName))
		}
		ext := strings.ToLower(path.Ext(asset.FileName))
		format := "woff2"
		switch ext {
		case ".woff":
			format = "woff"
		case ".ttf":
			format = "truetype"
		case ".otf":
			format = "opentype"
		}
		cssParts = append(cssParts, fmt.Sprintf("@font-face {\n  font-family: %q;\n  src: url('./%s') format(%q);\n  font-display: swap;\n}\n", family, asset.FileName, format))
	}

	proj.FontStylesheets = remainingSheets
	if len(cssParts) == 0 {
		return nil
	}

	proj.BundledFontCSS = true
	files = append(files, toolchain.File{
		Path:    "public/assets/fonts.css",
		Content: strings.Join(cssParts, "\n"),
	})
	return files
}
