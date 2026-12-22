---
name: art-direction-image-prompting
description: Establishes cohesive visual art direction, lighting, material vocabulary, aspect ratios, and MCP asset_upsert_image integration for generated project imagery. Use when generating or selecting hero, bento, or product visuals.
metadata:
  author: masih-awam
  version: "1.2.0"
---

# Art Direction & Image Prompting

Generated imagery should look like a cohesive studio shoot for one brand — never random stock or mismatched AI styles.

## 0. Mandatory Capability Check & Visual Media Matrix

Before falling back to text or SVG placeholders, **first check if reusable assets already exist** (`asset_list` or real reference URLs from `web_reference_inspect`) — **reuse existing assets whenever they fit** and do NOT regenerate photos for every project unless the required visual is genuinely missing.

If a needed raster visual is missing, **check your active harness/toolset for any image-generation capability** (e.g., Antigravity `image-generator` subagent, Codex/Minimax built-in image generation, or 3rd-party MCP tools like `generate_image`, Nano Banana, Flux, DALL-E).
- **If an image-generation tool is available and no suitable asset exists yet**: generate **1–3 cohesive raster visuals** for key visual slots and upload them via `asset_upsert_image` (`filePath` or `base64Data`) -> `type: "image"` (rendered with automatic `loading="lazy"` + skeleton shimmer).

| Media Type | When to Use | Workspace Target |
|---|---|---|
| **Generated Raster Image** | Hero editorial / abstract / 3D artwork, product / hardware / food / architecture photography, non-UI bento card visuals, avatars/portraits | `asset_upsert_image` -> `type: "image"` |
| **Inline Vector (`svg`)** | Brand logos, sponsor/customer logo strips, custom icons, node/pipeline connectors, technical schematics | `type: "svg"` (`currentColor` / `var(--primary)`) |
| **Native Studio Widgets** | Interactive UI mockups, `Chart`, `DataTable`, `Card`, `Form`, `Tabs` | `componentId` / canonical widget tree |

- **Fallback**: Only substitute rich multi-layer `type: "svg"` illustrations when the active harness genuinely has no image-generation tool.

## 1. Define a Unified Visual Bible Per Project

Before generating multiple images for the same project, lock:
- **Subject & Material**: e.g., *precision-machined dark titanium + frosted optical glass* (SaaS/devtool) or *warm architectural concrete + brushed brass* (editorial/commerce).
- **Lighting**: e.g., *soft diffused studio rim light, obsidian ambient backdrop* or *crisp northern daylight, soft natural shadows*.
- **Palette**: Align with the project's `designTokens` primary/neutral mood so images harmonize with both Light and Dark mode.
- **Camera / Framing**: Specify focal length & depth (*macro industrial photography*, *isometric architectural 3D render*, *shallow depth of field*).

## 2. Hard Negative Constraints

Always include these constraints in image-generation prompts:
- **Zero text, zero letters, zero numbers, zero watermarks, zero logos**.
- **Zero fake UI screenshots** (never ask an image generator to draw fake charts or buttons — use real Workspace `DataTable`, `Chart`, and `Card` widgets for UI, and reserve images for editorial/product/brand visuals).

## 3. Canvas-First Uniform Framing & Upload via MCP Assets Folder

- **Canvas-First Aspect Ratio Discipline**: Treat the layout grid as a fixed canvas that images conform to — NEVER let two side-by-side images render at mismatched heights ("gede sebelah"). Sibling images in the same row/grid MUST share identical explicit aspect ratios (`aspect-[4/3] w-full object-cover`, `aspect-video w-full object-cover`, or `aspect-square w-full object-cover`) unless an intentional asymmetric span explicitly aligns both edges.
- Match prompt framing to container aspect ratio (`16:9` for `aspect-video` / `aspect-[16/10]`, `4:3` for side cards, `1:1` for square tiles).
- Create an `Images` folder via `project_manage_folders(scope: "assets", name: "Images")` and pass `folderId` to `asset_upsert_image` (`filePath`, `base64Data`, or `sourceUrl`), then bind the returned `assetId` to a native `image` widget:
  ```json
  {
    "type": "image",
    "classes": "w-full aspect-video object-cover rounded-lg border border-border",
    "props": {
      "asset": "<assetId>",
      "alt": "\"Descriptive accessible alt text\""
    }
  }
  ```
- Always inspect `alt` text: describe what the image depicts concisely without starting with `"Image of..."`.
