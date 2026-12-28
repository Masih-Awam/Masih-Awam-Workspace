package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type previewScreenshotInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	ScreenID  string `json:"screenId,omitempty" jsonschema:"Optional screen element ID to capture (defaults to / or first screen)"`
	Viewport  string `json:"viewport,omitempty" jsonschema:"Viewport preset: desktop (1440x900, default), tablet (834x1112), or mobile (390x844)"`
	FullPage  bool   `json:"fullPage,omitempty" jsonschema:"When true, scrolls the page and captures the full document height without extra blank space"`
}

type referenceScreenshotInput struct {
	URL             string `json:"url" jsonschema:"Public HTTPS URL of the reference website or route to inspect (e.g. https://linear.app/pricing)"`
	Viewport        string `json:"viewport,omitempty" jsonschema:"Viewport preset: desktop (1440x900, default), tablet (834x1112), or mobile (390x844)"`
	FullPage        bool   `json:"fullPage,omitempty" jsonschema:"When true, scrolls the page and captures the full document height (up to 12000px)"`
	ScrollY         int    `json:"scrollY,omitempty" jsonschema:"Optional vertical scroll offset in pixels before capturing"`
	DismissOverlays *bool  `json:"dismissOverlays,omitempty" jsonschema:"Automatically dismiss/hide intro preloaders and cookie consent banners before capturing (default: true)"`
}

type referenceInspectInput struct {
	URL string `json:"url" jsonschema:"Public HTTPS URL of the reference website to inspect for sections, real images vs SVGs, video/canvas, and hover/scroll interactions"`
}

func registerScreenshotTool(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ui_preview_screenshot",
		Title:       "Capture UI Preview Screenshot",
		Description: "Render a project screen in a real headless browser and return a PNG screenshot so you can visually inspect layout, charts, contrast, and responsiveness.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in previewScreenshotInput) (*mcp.CallToolResult, any, error) {
		if deps.Screenshot == nil {
			return nil, nil, errors.New("visual screenshot capture is not configured on this server")
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, nil, actionableErr(err)
		}
		doc, err := studio.ParseDocument(p.Data)
		if err != nil {
			return nil, nil, actionableErr(err)
		}
		screenID, screenName, route, err := resolveScreenshotScreen(doc, in.ScreenID)
		if err != nil {
			return nil, nil, err
		}
		vp, width, height, err := resolveScreenshotViewport(in.Viewport, in.FullPage)
		if err != nil {
			return nil, nil, err
		}

		pngBytes, err := deps.Screenshot(ctx, ScreenshotRequest{
			Project:  *p,
			ScreenID: screenID,
			Width:    width,
			Height:   height,
			FullPage: in.FullPage,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("screenshot capture failed: %w", err)
		}

		diags := studio.ValidateProject(*p)
		valErrors, valWarnings := 0, 0
		for _, d := range diags {
			switch d.Severity {
			case "error":
				valErrors++
			case "warning":
				valWarnings++
			}
		}
		meta, _ := json.Marshal(map[string]any{
			"projectId":          p.ID,
			"screenId":           screenID,
			"screenName":         screenName,
			"route":              route,
			"viewport":           vp,
			"fullPage":           in.FullPage,
			"width":              width,
			"height":             height,
			"bytes":              len(pngBytes),
			"validationErrors":   valErrors,
			"validationWarnings": valWarnings,
			"qaGate":             "MANDATORY 1:1 VISUAL QA GATE: Inspect the returned PNG critically against your gathered web_reference_screenshot. Do NOT finish if ANY defect exists: missing nav icons/active indicator bar, missing top app header bar, double-border card-ception (e.g. Chart/Table wrapped in another bordered card), awkward multi-line wrapping on table IDs/dates, flat unstyled status text instead of semantic pills, centered footer link columns (must be items-start text-left), inputs missing px-3+ padding/border, footer obscured by fixed overlays, dead empty whitespace, clipped text, low contrast, or mobile overflow. Fix EVERY defect, re-shoot ui_preview_screenshot(fullPage: true) on desktop AND mobile AFTER your final edit, AND run project_validate (0 errors, 0 warnings) before reporting completion. Publishing is manual-only: NEVER call project_verify_publish automatically; run it only when the user explicitly requests publication.",
		})
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.ImageContent{Data: pngBytes, MIMEType: "image/png"},
				&mcp.TextContent{Text: string(meta)},
			},
		}, nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "web_reference_screenshot",
		Title:       "Capture Reference Website Screenshot",
		Description: "Capture a real headless browser PNG screenshot of a public HTTPS reference website URL so you can inspect its exact layout, colors, typography, and components 1:1 before building.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in referenceScreenshotInput) (*mcp.CallToolResult, any, error) {
		if deps.ReferenceScreenshot == nil {
			return nil, nil, errors.New("reference screenshot capture is not configured on this server")
		}
		targetURL := strings.TrimSpace(in.URL)
		if targetURL == "" {
			return nil, nil, errors.New("url is required")
		}
		vp, width, height, err := resolveScreenshotViewport(in.Viewport, in.FullPage)
		if err != nil {
			return nil, nil, err
		}

		dismissOverlays := true
		if in.DismissOverlays != nil {
			dismissOverlays = *in.DismissOverlays
		}

		pngBytes, err := deps.ReferenceScreenshot(ctx, ReferenceScreenshotRequest{
			URL:             targetURL,
			Width:           width,
			Height:          height,
			FullPage:        in.FullPage,
			ScrollY:         in.ScrollY,
			DismissOverlays: dismissOverlays,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("reference screenshot failed: %w", err)
		}

		meta, _ := json.Marshal(map[string]any{
			"url":      targetURL,
			"viewport": vp,
			"fullPage": in.FullPage,
			"width":    width,
			"height":   height,
			"bytes":    len(pngBytes),
		})
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.ImageContent{Data: pngBytes, MIMEType: "image/png"},
				&mcp.TextContent{Text: string(meta)},
			},
		}, nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "web_reference_inspect",
		Title:       "Inspect Reference Website DOM & Media",
		Description: "Render a public HTTPS reference URL in headless Chromium and return a structured summary of its sections, headings, real <img> URLs (vs inline <svg>/<video>/<canvas>), and hover/scroll/lazy-load interactions.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in referenceInspectInput) (*mcp.CallToolResult, map[string]any, error) {
		if deps.ReferenceInspect == nil {
			return nil, nil, errors.New("reference DOM inspection is not configured on this server")
		}
		targetURL := strings.TrimSpace(in.URL)
		if targetURL == "" {
			return nil, nil, errors.New("url is required")
		}
		summary, err := deps.ReferenceInspect(ctx, targetURL)
		if err != nil {
			return nil, nil, fmt.Errorf("reference inspect failed: %w", err)
		}
		return nil, summary, nil
	})
}

func resolveScreenshotScreen(doc map[string]any, requestedID string) (string, string, string, error) {
	rawEls, _ := doc["elements"].([]any)
	type scrInfo struct {
		id, name, route string
	}
	var screens []scrInfo
	for _, raw := range rawEls {
		el, ok := raw.(map[string]any)
		if !ok || stringProp(el, "kind") != "screen" {
			continue
		}
		screens = append(screens, scrInfo{
			id:    stringProp(el, "id"),
			name:  stringProp(el, "name"),
			route: stringProp(el, "route"),
		})
	}
	if len(screens) == 0 {
		return "", "", "", errors.New("project has no screens to screenshot; create at least one screen with ui_upsert_screen first")
	}
	req := strings.TrimSpace(requestedID)
	if req != "" {
		for _, s := range screens {
			if s.id == req || s.route == req || strings.EqualFold(s.name, req) {
				return s.id, s.name, s.route, nil
			}
		}
		return "", "", "", fmt.Errorf("screen %q not found in project", req)
	}
	for _, s := range screens {
		if s.route == "/" {
			return s.id, s.name, s.route, nil
		}
	}
	return screens[0].id, screens[0].name, screens[0].route, nil
}

func resolveScreenshotViewport(raw string, _ bool) (string, int, int, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "desktop":
		return "desktop", 1440, 900, nil
	case "tablet":
		return "tablet", 834, 1112, nil
	case "mobile":
		return "mobile", 390, 844, nil
	default:
		return "", 0, 0, fmt.Errorf("invalid viewport %q: expected desktop, tablet, or mobile", raw)
	}
}
