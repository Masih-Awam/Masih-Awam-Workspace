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

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

const (
	maxOOXMLEntries         = 500
	maxOOXMLUncompressed    = 32 << 20 // 32 MiB zip-bomb guard
	maxOOXMLSingleEntrySize = 8 << 20  // 8 MiB per XML part
	maxPDFPreviewPages      = 20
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
			Metadata:   ArtifactMetadata{DecodeVerified: true, PageCount: 1},
		}, nil
	}
	if !hasPptPres || slideCount == 0 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: pptx missing presentation or slides", ErrArtifactInvalid)
	}
	return validatedArtifactInfo{
		Category:   "document",
		ViewerKind: "document",
		MediaType:  "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		Metadata:   ArtifactMetadata{DecodeVerified: true, PageCount: slideCount},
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
		return nil, fmt.Errorf("%w: %s entry %q exceeds size limit", ErrArtifactInvalid, "ooxml", f.Name)
	}
	return data, nil
}

func extractDocxBlocks(stagePath string) ([]DocumentBlock, error) {
	zr, err := zip.OpenReader(stagePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = zr.Close() }()

	var docXML []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docXML, err = readZipEntryBounded(f)
			if err != nil {
				return nil, err
			}
			break
		}
	}
	if len(docXML) == 0 {
		return nil, fmt.Errorf("%w: missing word/document.xml", ErrArtifactInvalid)
	}

	dec := xml.NewDecoder(strings.NewReader(string(docXML)))
	var blocks []DocumentBlock
	var inTable, inRow, inCell, inPara, inText bool
	var curStyle string
	var paraBuf strings.Builder
	var curRow []string
	var curRows [][]string

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: malformed word/document.xml: %v", ErrArtifactInvalid, err)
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
					curRow = append(curRow, strings.TrimSpace(paraBuf.String()))
					paraBuf.Reset()
					inCell = false
				}
			case "tr":
				if inRow && len(curRow) > 0 {
					curRows = append(curRows, curRow)
				}
				inRow = false
			case "tbl":
				if inTable && len(curRows) > 0 {
					blocks = append(blocks, DocumentBlock{Type: "table", Rows: curRows})
				}
				inTable = false
			}
		}
	}
	return blocks, nil
}

func extractPptxSlides(stagePath string) ([]DocumentSlide, error) {
	zr, err := zip.OpenReader(stagePath)
	if err != nil {
		return nil, err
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

	var slides []DocumentSlide
	for _, entry := range entries {
		raw, rErr := readZipEntryBounded(entry.file)
		if rErr != nil {
			return nil, rErr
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
				return nil, fmt.Errorf("%w: malformed slide xml: %v", ErrArtifactInvalid, err)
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
	return slides, nil
}

func (r *ArtifactRegistry) previewDir(projectID, artifactID string) string {
	projDir, _, _, _ := r.projectDirs(projectID)
	return filepath.Join(projDir, "previews", artifactID)
}

func (r *ArtifactRegistry) renderPDFPages(ctx context.Context, projectID string, rec ArtifactRecord, blobPath string) ([]string, string, error) {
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

	pdftoppmBin, err := exec.LookPath("pdftoppm")
	if err != nil {
		return nil, "pdftoppm is unavailable on this host; download the PDF to view locally.", nil
	}
	caps := DiscoverCapabilities()
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		return nil, "Isolated PDF renderer unavailable (" + reason + "); download the PDF to view locally.", nil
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
	cmd := exec.CommandContext(pCtx, pdftoppmBin, "-png", "-r", "144", "-f", "1", "-l", strconv.Itoa(maxPDFPreviewPages), "input.pdf", "out/page")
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

	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return nil, "", err
	}
	urls := make([]string, 0, len(pngNames))
	for i, name := range pngNames {
		dst := filepath.Join(outDir, fmt.Sprintf("page-%03d.png", i+1))
		if _, _, cpErr := stageAndHashFile(filepath.Join(tmpOut, name), dst, r.policy.MaxArtifactBytes); cpErr != nil {
			return nil, "", cpErr
		}
		urls = append(urls, fmt.Sprintf("/api/v1/projects/%s/ide/artifacts/%s/preview/page/%d", projectID, rec.ID, i+1))
	}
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
		blocks, dErr := extractDocxBlocks(blobPath)
		if dErr != nil {
			return DocumentPreview{}, dErr
		}
		return DocumentPreview{
			ArtifactID: rec.ID,
			Kind:       "docx",
			Filename:   rec.Filename,
			PageCount:  1,
			Blocks:     blocks,
		}, nil
	case ext == ".pptx" || strings.Contains(rec.MediaType, "presentationml"):
		slides, sErr := extractPptxSlides(blobPath)
		if sErr != nil {
			return DocumentPreview{}, sErr
		}
		return DocumentPreview{
			ArtifactID: rec.ID,
			Kind:       "pptx",
			Filename:   rec.Filename,
			PageCount:  len(slides),
			Slides:     slides,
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
