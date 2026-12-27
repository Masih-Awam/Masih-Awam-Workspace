package execbroker

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

const (
	maxOOXMLEntries         = 500
	maxOOXMLUncompressed    = 32 << 20 // 32 MiB zip-bomb guard
	maxOOXMLSingleEntrySize = 8 << 20  // 8 MiB per XML part
	maxPDFPreviewPages      = 20
	maxArtifactPreviewBytes = 16 << 20 // 16 MiB per PDF preview batch
	maxDocxBlocks           = 500
	maxPptxSlides           = 50
	maxDocTextChars         = 200_000
	officePreviewWarning    = "Structured text preview only (not faithful Office layout rendering). Download to view original formatting."
)

var slideFileRe = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

// DocumentBlock represents a structured plain-text block extracted from a DOCX document.
type DocumentBlock struct {
	Type string     `json:"type"` // "heading" | "paragraph" | "table"
	Text string     `json:"text,omitempty"`
	Rows [][]string `json:"rows,omitempty"`
}

// DocumentSlide represents one slide extracted from a PPTX deck.
type DocumentSlide struct {
	Index   int      `json:"index"`
	Title   string   `json:"title"`
	Bullets []string `json:"bullets"`
}

// DocumentPreview holds a safe, script-free preview representation for PDF, DOCX, or PPTX artifacts.
type DocumentPreview struct {
	ArtifactID string          `json:"artifactId"`
	Kind       string          `json:"kind"` // "pdf" | "docx" | "pptx"
	Filename   string          `json:"filename"`
	PageCount  int             `json:"pageCount"`
	Pages      []string        `json:"pages,omitempty"`
	Blocks     []DocumentBlock `json:"blocks,omitempty"`
	Slides     []DocumentSlide `json:"slides,omitempty"`
	Warning    string          `json:"warning,omitempty"`
}

func validateOOXMLArtifact(stagePath, kind string) (validatedArtifactInfo, error) {
	zr, err := zip.OpenReader(stagePath)
	if err != nil {
		return validatedArtifactInfo{}, fmt.Errorf("%w: invalid %s archive: %v", ErrArtifactInvalid, kind, err)
	}
	defer func() { _ = zr.Close() }()

	if len(zr.File) > maxOOXMLEntries {
		return validatedArtifactInfo{}, fmt.Errorf("%w: %s exceeds %d archive entries", ErrArtifactInvalid, kind, maxOOXMLEntries)
	}

	var totalUncompressed uint64
	hasContentTypes := false
	hasWordDoc := false
	hasPptPres := false
	slideCount := 0

	for _, f := range zr.File {
		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > maxOOXMLUncompressed {
			return validatedArtifactInfo{}, fmt.Errorf("%w: %s uncompressed size exceeds safety limit", ErrArtifactInvalid, kind)
		}
		switch {
		case f.Name == "[Content_Types].xml":
			hasContentTypes = true
		case f.Name == "word/document.xml":
			hasWordDoc = true
		case f.Name == "ppt/presentation.xml":
			hasPptPres = true
		case slideFileRe.MatchString(f.Name):
			slideCount++
		}
	}

	if !hasContentTypes {
		return validatedArtifactInfo{}, fmt.Errorf("%w: %s missing [Content_Types].xml", ErrArtifactInvalid, kind)
	}
	if kind == "docx" {
		if !hasWordDoc {
			return validatedArtifactInfo{}, fmt.Errorf("%w: docx missing word/document.xml", ErrArtifactInvalid)
		}
		return validatedArtifactInfo{
			Category:   "document",
			ViewerKind: "document",
			MediaType:  "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			Metadata: ArtifactMetadata{
				DecodeVerified: false,
				PageCount:      1,
				Warning:        officePreviewWarning,
			},
		}, nil
	}
	if !hasPptPres || slideCount == 0 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: pptx missing presentation or slides", ErrArtifactInvalid)
	}
	return validatedArtifactInfo{
		Category:   "document",
		ViewerKind: "document",
		MediaType:  "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		Metadata: ArtifactMetadata{
			DecodeVerified: false,
			PageCount:      slideCount,
			Warning:        officePreviewWarning,
		},
	}, nil
}

func readZipEntryBounded(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxOOXMLSingleEntrySize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxOOXMLSingleEntrySize {
		return nil, fmt.Errorf("%w: ooxml entry %q exceeds size limit", ErrArtifactInvalid, f.Name)
	}
	return data, nil
}

func extractDocxBlocks(stagePath string) ([]DocumentBlock, bool, error) {
	zr, err := zip.OpenReader(stagePath)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = zr.Close() }()

	var docXML []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docXML, err = readZipEntryBounded(f)
			if err != nil {
				return nil, false, err
			}
			break
		}
	}
	if len(docXML) == 0 {
		return nil, false, fmt.Errorf("%w: missing word/document.xml", ErrArtifactInvalid)
	}

	dec := xml.NewDecoder(strings.NewReader(string(docXML)))
	var blocks []DocumentBlock
	var inTable, inRow, inCell, inPara, inText bool
	var curStyle string
	var paraBuf strings.Builder
	var curRow []string
	var curRows [][]string
	totalChars := 0
	truncated := false

	for !truncated {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, false, fmt.Errorf("%w: malformed word/document.xml: %v", ErrArtifactInvalid, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tbl":
				inTable = true
				curRows = nil
			case "tr":
				if inTable {
					inRow = true
					curRow = nil
				}
			case "tc":
				if inRow {
					inCell = true
					paraBuf.Reset()
				}
			case "p":
				inPara = true
				curStyle = ""
				if !inCell {
					paraBuf.Reset()
				} else if paraBuf.Len() > 0 {
					paraBuf.WriteByte(' ')
				}
			case "pStyle":
				if inPara {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							curStyle = a.Value
						}
					}
				}
			case "t":
				if inPara {
					inText = true
				}
			case "br":
				if inPara {
					paraBuf.WriteByte('\n')
				}
			}
		case xml.CharData:
			if inText {
				paraBuf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				inPara = false
				if !inCell {
					txt := strings.TrimSpace(paraBuf.String())
					if txt != "" {
						if len(blocks) >= maxDocxBlocks || totalChars+len(txt) > maxDocTextChars {
							truncated = true
							break
						}
						totalChars += len(txt)
						kind := "paragraph"
						low := strings.ToLower(curStyle)
						if strings.Contains(low, "heading") || strings.Contains(low, "title") {
							kind = "heading"
						}
						blocks = append(blocks, DocumentBlock{Type: kind, Text: txt})
					}
					paraBuf.Reset()
				}
			case "tc":
				if inCell {
					cellTxt := strings.TrimSpace(paraBuf.String())
					totalChars += len(cellTxt)
					curRow = append(curRow, cellTxt)
					paraBuf.Reset()
					inCell = false
					if totalChars > maxDocTextChars {
						truncated = true
					}
				}
			case "tr":
				if inRow && len(curRow) > 0 {
					curRows = append(curRows, curRow)
				}
				inRow = false
			case "tbl":
				if inTable && len(curRows) > 0 {
					if len(blocks) >= maxDocxBlocks {
						truncated = true
						break
					}
					blocks = append(blocks, DocumentBlock{Type: "table", Rows: curRows})
				}
				inTable = false
			}
		}
	}
	return blocks, truncated, nil
}

func extractPptxSlides(stagePath string) ([]DocumentSlide, bool, error) {
	zr, err := zip.OpenReader(stagePath)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = zr.Close() }()

	type indexedSlide struct {
		num  int
		file *zip.File
	}
	var entries []indexedSlide
	for _, f := range zr.File {
		m := slideFileRe.FindStringSubmatch(f.Name)
		if len(m) == 2 {
			n, _ := strconv.Atoi(m[1])
			entries = append(entries, indexedSlide{num: n, file: f})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].num < entries[j].num })

	truncated := false
	if len(entries) > maxPptxSlides {
		entries = entries[:maxPptxSlides]
		truncated = true
	}

	var slides []DocumentSlide
	totalChars := 0
	for _, entry := range entries {
		if totalChars >= maxDocTextChars {
			truncated = true
			break
		}
		raw, rErr := readZipEntryBounded(entry.file)
		if rErr != nil {
			return nil, false, rErr
		}
		dec := xml.NewDecoder(strings.NewReader(string(raw)))
		var shapes [][]string
		var curShape []string
		var paraBuf strings.Builder
		var inShape, inPara, inText bool

		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, false, fmt.Errorf("%w: malformed slide xml: %v", ErrArtifactInvalid, err)
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "sp":
					inShape = true
					curShape = nil
				case "p":
					if inShape {
						inPara = true
						paraBuf.Reset()
					}
				case "t":
					if inPara {
						inText = true
					}
				}
			case xml.CharData:
				if inText {
					paraBuf.Write(t)
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "t":
					inText = false
				case "p":
					if inPara {
						if txt := strings.TrimSpace(paraBuf.String()); txt != "" {
							totalChars += len(txt)
							curShape = append(curShape, txt)
						}
						paraBuf.Reset()
						inPara = false
					}
				case "sp":
					if inShape && len(curShape) > 0 {
						shapes = append(shapes, curShape)
					}
					inShape = false
				}
			}
		}

		title := fmt.Sprintf("Slide %d", entry.num)
		var bullets []string
		for si, paras := range shapes {
			if si == 0 && len(paras) > 0 {
				title = paras[0]
				bullets = append(bullets, paras[1:]...)
			} else {
				bullets = append(bullets, paras...)
			}
		}
		slides = append(slides, DocumentSlide{
			Index:   entry.num,
			Title:   title,
			Bullets: bullets,
		})
	}
	return slides, truncated, nil
}

func (r *ArtifactRegistry) previewDir(projectID, artifactID string) string {
	projDir, _, _, _ := r.projectDirs(projectID)
	return filepath.Join(projDir, "previews", artifactID)
}

func dirSizeBytes(dir string) int64 {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func (r *ArtifactRegistry) enforceProjectPreviewQuota(projectID, keepArtifactID string, maxPreviewQuota int64) {
	if maxPreviewQuota <= 0 {
		return
	}
	projDir, _, _, _ := r.projectDirs(projectID)
	previewsRoot := filepath.Join(projDir, "previews")
	entries, err := os.ReadDir(previewsRoot)
	if err != nil {
		return
	}
	type prevEntry struct {
		path    string
		modTime time.Time
		size    int64
	}
	var list []prevEntry
	var total int64
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".tmp-") {
			continue
		}
		p := filepath.Join(previewsRoot, e.Name())
		sz := dirSizeBytes(p)
		total += sz
		if e.Name() == keepArtifactID {
			continue
		}
		info, _ := e.Info()
		mt := time.Time{}
		if info != nil {
			mt = info.ModTime()
		}
		list = append(list, prevEntry{path: p, modTime: mt, size: sz})
	}
	if total <= maxPreviewQuota {
		return
	}
	sort.Slice(list, func(i, j int) bool { return list[i].modTime.Before(list[j].modTime) })
	for _, item := range list {
		if total <= maxPreviewQuota {
			break
		}
		_ = os.RemoveAll(item.path)
		total -= item.size
	}
}

func (r *ArtifactRegistry) renderPDFPages(ctx context.Context, projectID string, rec ArtifactRecord, blobPath string) ([]string, string, error) {
	mu := r.previewLock(projectID, rec.ID)
	mu.Lock()
	defer mu.Unlock()

	outDir := r.previewDir(projectID, rec.ID)
	if entries, err := os.ReadDir(outDir); err == nil {
		var existing []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "page-") && strings.HasSuffix(e.Name(), ".png") {
				existing = append(existing, e.Name())
			}
		}
		if len(existing) > 0 {
			sort.Strings(existing)
			urls := make([]string, len(existing))
			for i := range existing {
				urls[i] = fmt.Sprintf("/api/v1/projects/%s/ide/artifacts/%s/preview/page/%d", projectID, rec.ID, i+1)
			}
			return urls, "", nil
		}
	}

	caps := DiscoverCapabilities()
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		return nil, "Isolated PDF renderer unavailable (" + reason + "); download the PDF to view locally.", nil
	}
	pdfProbe, admErr := VerifyTrustedAdmission(caps, "pdftoppm", false)
	if admErr != nil {
		return nil, "Trusted pdftoppm renderer is not provisioned (" + admErr.Error() + "); download the PDF to view locally.", nil
	}

	tmpDir, err := os.MkdirTemp("", "mawam-pdf-preview-*")
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	inCopy := filepath.Join(tmpDir, "input.pdf")
	if _, _, cErr := stageAndHashFile(blobPath, inCopy, r.policy.MaxArtifactBytes); cErr != nil {
		return nil, "", cErr
	}
	tmpOut := filepath.Join(tmpDir, "out")
	if err := os.MkdirAll(tmpOut, 0o700); err != nil {
		return nil, "", err
	}

	pCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pCtx, pdfProbe.BinaryPath, "-png", "-r", "144", "-f", "1", "-l", strconv.Itoa(maxPDFPreviewPages), "input.pdf", "out/page")
	cmd.Dir = tmpDir
	limits := sandboxd.DefaultRuntimeLimits()
	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload("pdf-prev-"+rec.ID, tmpDir, cmd, sandboxd.SandboxOptions{
		ReadOnlyWorkDir: false,
		IsolateNet:      true,
		Limits:          limits,
		Driver:          caps.Sandbox.ActiveDriver,
	})
	if sbErr != nil {
		return nil, "Isolated PDF renderer failed to start; download to view locally.", nil
	}
	runErr := cmd.Run()
	cleanup()
	if runErr != nil {
		return nil, "PDF page rendering failed inside sandbox; download to view locally.", nil
	}

	rendered, rErr := os.ReadDir(tmpOut)
	if rErr != nil {
		return nil, "", rErr
	}
	var pngNames []string
	for _, e := range rendered {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".png") {
			pngNames = append(pngNames, e.Name())
		}
	}
	sort.Strings(pngNames)
	if len(pngNames) == 0 {
		return nil, "PDF produced zero renderable pages; download to view locally.", nil
	}
	if len(pngNames) > maxPDFPreviewPages {
		pngNames = pngNames[:maxPDFPreviewPages]
	}

	projDir, _, _, _ := r.projectDirs(projectID)
	previewsRoot := filepath.Join(projDir, "previews")
	if err := os.MkdirAll(previewsRoot, 0o750); err != nil {
		return nil, "", err
	}
	stageOutDir := filepath.Join(previewsRoot, ".tmp-"+rec.ID+"-"+uuid.NewString()[:8])
	if err := os.MkdirAll(stageOutDir, 0o750); err != nil {
		return nil, "", err
	}
	defer func() { _ = os.RemoveAll(stageOutDir) }()

	var batchBytes int64
	urls := make([]string, 0, len(pngNames))
	for i, name := range pngNames {
		srcPNG := filepath.Join(tmpOut, name)
		if _, vErr := validateRasterImage(srcPNG, "png"); vErr != nil {
			return nil, "Rendered PDF page failed PNG validation; download to view locally.", nil
		}
		dst := filepath.Join(stageOutDir, fmt.Sprintf("page-%03d.png", i+1))
		_, sz, cpErr := stageAndHashFile(srcPNG, dst, r.policy.MaxArtifactBytes)
		if cpErr != nil {
			return nil, "", cpErr
		}
		batchBytes += sz
		if batchBytes > maxArtifactPreviewBytes {
			return nil, "PDF preview exceeds per-artifact 16 MiB cache budget; download to view locally.", nil
		}
		urls = append(urls, fmt.Sprintf("/api/v1/projects/%s/ide/artifacts/%s/preview/page/%d", projectID, rec.ID, i+1))
	}

	_ = os.RemoveAll(outDir)
	if err := os.Rename(stageOutDir, outDir); err != nil {
		return nil, "", err
	}
	r.enforceProjectPreviewQuota(projectID, rec.ID, r.policy.MaxProjectQuotaBytes/2)

	warn := ""
	if rec.Metadata.PageCount > maxPDFPreviewPages {
		warn = fmt.Sprintf("Showing first %d of %d pages.", maxPDFPreviewPages, rec.Metadata.PageCount)
	}
	return urls, warn, nil
}

// BuildDocumentPreview returns a safe, script-free preview payload for PDF, DOCX, or PPTX artifacts.
func (r *ArtifactRegistry) BuildDocumentPreview(ctx context.Context, projectID, artifactID string) (DocumentPreview, error) {
	rec, err := r.Get(ctx, projectID, artifactID)
	if err != nil {
		return DocumentPreview{}, err
	}
	if rec.Quarantined {
		return DocumentPreview{}, fmt.Errorf("%w: quarantined artifacts cannot be previewed", ErrPolicyDenied)
	}
	_, blobsDir, _, _ := r.projectDirs(projectID)
	blobPath := filepath.Join(blobsDir, rec.ID+".bin")
	if _, err := os.Stat(blobPath); err != nil {
		return DocumentPreview{}, ErrArtifactNotFound
	}

	ext := strings.ToLower(filepath.Ext(rec.Filename))
	switch {
	case rec.MediaType == "application/pdf" || ext == ".pdf":
		pages, warn, pErr := r.renderPDFPages(ctx, projectID, rec, blobPath)
		if pErr != nil {
			return DocumentPreview{}, pErr
		}
		pc := len(pages)
		if rec.Metadata.PageCount > pc {
			pc = rec.Metadata.PageCount
		}
		return DocumentPreview{
			ArtifactID: rec.ID,
			Kind:       "pdf",
			Filename:   rec.Filename,
			PageCount:  pc,
			Pages:      pages,
			Warning:    warn,
		}, nil
	case ext == ".docx" || strings.Contains(rec.MediaType, "wordprocessingml"):
		blocks, truncated, dErr := extractDocxBlocks(blobPath)
		if dErr != nil {
			return DocumentPreview{}, dErr
		}
		warn := officePreviewWarning
		if truncated {
			warn += " Output truncated to bounded preview limits."
		}
		return DocumentPreview{
			ArtifactID: rec.ID,
			Kind:       "docx",
			Filename:   rec.Filename,
			PageCount:  1,
			Blocks:     blocks,
			Warning:    warn,
		}, nil
	case ext == ".pptx" || strings.Contains(rec.MediaType, "presentationml"):
		slides, truncated, sErr := extractPptxSlides(blobPath)
		if sErr != nil {
			return DocumentPreview{}, sErr
		}
		warn := officePreviewWarning
		if truncated {
			warn += fmt.Sprintf(" Output truncated at %d slides / bounded text limit.", maxPptxSlides)
		}
		return DocumentPreview{
			ArtifactID: rec.ID,
			Kind:       "pptx",
			Filename:   rec.Filename,
			PageCount:  len(slides),
			Slides:     slides,
			Warning:    warn,
		}, nil
	default:
		return DocumentPreview{}, fmt.Errorf("%w: artifact %q does not support document preview", ErrArtifactInvalid, rec.Filename)
	}
}

// OpenPreviewPage opens a cached rendered PNG page for a PDF artifact.
func (r *ArtifactRegistry) OpenPreviewPage(ctx context.Context, projectID, artifactID string, pageNum int) (*os.File, error) {
	if pageNum < 1 || pageNum > maxPDFPreviewPages {
		return nil, ErrArtifactNotFound
	}
	rec, err := r.Get(ctx, projectID, artifactID)
	if err != nil {
		return nil, err
	}
	if rec.Quarantined {
		return nil, ErrPolicyDenied
	}
	pagePath := filepath.Join(r.previewDir(projectID, rec.ID), fmt.Sprintf("page-%03d.png", pageNum))
	f, err := os.Open(pagePath)
	if err != nil {
		return nil, ErrArtifactNotFound
	}
	return f, nil
}
