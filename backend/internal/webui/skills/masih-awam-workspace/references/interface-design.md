# Interface Layer Guide (`designTokens`, `uiComponent`, `block`, `screen`, `asset`)

## 1. Configure Design Systems First (`ui_update_design_tokens`)
- **Always edit `designTokens` first** when starting or restyling a project (`stylePreset`, `colors`, `darkColors`, `fonts`, `radius`, `contentWidth`, `wideWidth`).
- Set `stylePreset` (`shadcn` | `fluent` | `material` | `apple` | `linear` | `brutalist`) independently from your domain brand palette (`colors` & `darkColors` in kebab-case).
- Every `uiComponent` and `screen` inherits these semantic CSS variables automatically (including Light/Dark mode).

## 2. Discover Project Components & Blocks (Read-Only)
Before building screens, read:
- `workspace://projects/{id}/components` — lists all `uiComponent` elements (`Card`, `Badge`, `Button`, `Input`, `Form`, `Table`, `Alert`, etc.) with their `id`s.
- `workspace://projects/{id}/blocks` — lists existing reusable `block`s with their `inputs` and `events`.

## 3. Reuse `uiComponent` via `componentId` (Never Edit `uiComponent` Manually)
- **Never edit `uiComponent` elements manually** — keep all UI components governed solely by `designTokens` for global consistency.
- **Interactive Controls (`Switch`, `Checkbox`, `Select`, `Tabs`, `Accordion`, `Dialog`, `Drawer`, `RadioGroup`, `Slider`, `Chart`, `Table`) are built-in `uiComponent`s**: always look up their `id` in `workspace://projects/{id}/components` and place them with `componentId` + `props.variable` / `props.checked` (e.g. `Switch` for billing toggles — NEVER hand-draw fake non-interactive switches out of `container`s).
- **Auto-resolved Shadcn `type` IDs**: Passing shadcn widget IDs directly as `type` (`card`, `badge`, `tabs`, `dropdown-menu`, `popover`, `progress`, `alert`, `accordion`, `table`, `data-table`, `chart`, etc.) automatically resolves to the project's canonical primitive `type` + `componentId`! You can still pass primitive `type` + `componentId` explicitly too.
- **Clickable Card / Container as Button & Real Action Triggers**:
  - Primitive `type: "button"` widgets support `props.variant` (`default`/`primary`, `secondary`, `outline`, `ghost`, `destructive`, `link`), `props.size` (`default`, `sm`, `lg`, `icon`, `icon-sm`, `icon-lg`), and `props.href` (`#anchor` smooth-scroll or `https://...`).
  - When a `Card` (`componentId` of `Card`) acts as a clickable card, set `props.interactive: "true"` plus `props.onClick` / `props.screenId` / `props.href: "#..."` — it will automatically get `role="button"`, keyboard Enter/Space support, cursor pointer, and lift/border hover micro-interactions.
  - Circular icon-only `→` buttons inside cards and `"Learn more →"` CTAs MUST be real `type: "button"` (with `icon` / `label`) or `type: "link"` widgets — NEVER static `type: "text"` or decorative containers!
- When placing a button, card, badge, input, form, or alert on a screen or block, attach `"componentId": "<uiComponent.id>"` and **omit `classes`** so the Studio renderer inherits `uiComponent.classes` and `designTokens` instead of replacing them.
- On pure layout wrapper `container`s (without `componentId`), use **only semantic token classes** (`bg-background`, `bg-card`, `text-foreground`, `text-muted-foreground`, `border-border`, `bg-primary`, `text-primary`, `border-primary`, `bg-accent`) — hardcoded colors (`bg-[#...]`, `bg-white`, `bg-black`, `bg-indigo-500`, `text-zinc-400`, or raw hex/rgb/rgba in `prototypeCss` / `style`) are **hard-rejected** by MCP!
- In `prototypeCss`, ALWAYS use CSS variables (`var(--primary)`, `var(--background)`, `var(--card)`, `var(--border)`, `var(--foreground)`) and `color-mix(in srgb, var(--primary) 22%, transparent)` for glows, glass surfaces, and hover highlights so changing `Primary` in Design Tokens immediately re-themes the entire app.
- **Hover Contrast Rule**: Never override `background` with `var(--card)` or `var(--muted)` on a generic `:hover` class applied to inverted surfaces (`bg-foreground text-background`, `bg-primary text-primary-foreground`). For universal card hover rules, animate `border-color`, `box-shadow`, or `transform`, or guard background changes with `:not(.bg-foreground):not(.bg-primary)`.

## 4. Extract Repeated UI into `block` + `blockInstance` (OutSystems Block Isolation)
- Navigation rails, top command bars, KPI cards, and reusable headers MUST be defined once with `ui_upsert_block` (declaring `inputs`, `locals`, and `events`) and mounted on screens via `type: "blockInstance"` with `props: { "blockId": "<block.id>", "in:<inputId>": "<expr>" }`.
- Blocks receive data down via `block.inputs`, hold internal transient state in `block.locals`, handle their own UI events via Block Actions (`ownerId: block.id`), and notify parent screens up via `block.events` (`triggerEvent` -> parent Screen Action).

## 5. Screen State, Polarity & Event Binding (`ui_upsert_screen`)
- **Per-screen `colorMode` (`"light"` | `"dark"`)**: When a site mixes dark marketing/pricing pages with light auth pages (or vice versa), pass `colorMode: "dark"` or `"light"` on `ui_upsert_screen` so the screen natively switches between `colors` and `darkColors` from `designTokens` without manual root color overrides.
- **OutSystems Screen Scoping (MANDATORY)**: Never leave an interactive screen empty under `Screens -> <Name>`. Declare typed `locals` (for all transient UI/form state: modals, active tabs/slides, form inputs) and `inputs` (for route/query parameters) on `ui_upsert_screen`.
- Wire `handlers` (`onInitialize`, `onReady`) and widget events (`onClick`, `onSubmit`) strictly to **Screen Actions** (`clientAction` with `ownerId: screen.id`), which in turn call shared `clientAction`s if reusable.
- Use `type: "list"` + `expression` widgets when rendering dynamic collections from `locals`.

## 6. Component Variants, Sizes & States (`props`)
Use canonical `props` keys on widget instances instead of custom `classes`:
- **Actions (`button`, `button-group`, `toggle`, `toggle-group`)**: `variant` (`default`/`secondary`/`outline`/`ghost`/`destructive`/`link`), `size` (`default`/`sm`/`lg`/`icon`/`icon-sm`/`icon-lg`), `disabled` (`"true"`/`"false"`), `loading` (`"true"`/`"false"`), `type` (`"single"`/`"multiple"`).
- **Feedback (`toast`/`sonner`, `alert`, `badge`, `progress`, `spinner`, `skeleton`, `empty`)**: `variant` (`default`/`success`/`info`/`warning`/`error`/`destructive`/`loading`/`outline`/`muted`), `dismissible` (`"true"`/`"false"`), `position`, `indeterminate` (`"true"`/`"false"`), `size` (`sm`/`default`/`lg`), `title`, `description`.
- **Forms (`input`, `textarea`, `select`, `native-select`, `combobox`, `checkbox`, `switch`, `radio-group`, `slider`, `input-otp`, `calendar`, `date-picker`, `input-group`, `field`, `form`, `questionnaire`, `label`)**: `disabled`, `readOnly`, `invalid`, `required`, `size` (`default`/`sm`), `mode` (`single`/`range`/`multiple` for `calendar`), `checked` (`"true"`/`"false"`/`"indeterminate"`), `helperText`, `errorText`.
- **Layout, Navigation, Overlays & Data (`card`, `item`, `aspect-ratio`, `sidebar`, `tabs`, `accordion`, `breadcrumb`, `pagination`, `carousel`, `resizable`, `scroll-area`, `direction`, `dialog`, `alert-dialog`, `sheet`, `drawer`, `popover`, `hover-card`, `dropdown-menu`, `tooltip`, `avatar`, `table`/`data-table`, `chart`)**: `variant` (`default`/`line`, `default`/`destructive`, `sidebar`/`floating`/`inset`, `default`/`outline`/`muted`), `collapsible` (`offcanvas`/`icon`/`none`), `side`/`align`, `ratio`, `chartType` (`bar`/`line`/`area`/`pie`/`donut`), `size` (`sm`/`md`/`lg`/`xl` for overlays; `default`/`sm`/`xs` for `item`/`card`/`pagination`), `separator` (`chevron`/`slash`/`dot`), `loop`/`showDots`, `withHandle`, `orientation` (`both`/`vertical`/`horizontal`), `dir` (`ltr`/`rtl`), `status` (`none`/`online`/`offline`/`busy`), `density` (`default`/`compact`), `loading`, `emptyMessage`.
- **Content & Messaging (`code-block`, `kbd`, `marker`, `bubble`, `trace`, `attachment`, `message`, `message-scroller`)**: `language`, `showLineNumbers`, `copyable`, `size` (`sm`/`default`/`lg` for `kbd`), `variant` (`incoming`/`outgoing` for `bubble`; `default`/`primary`/`success`/`warning`/`destructive` for `marker`), `status` (`default`/`running`/`success`/`warning`/`error` for `trace`), `removable`, `density` (`default`/`compact`).

## Generated & Local Images (`asset_upsert_image` & `asset_list`)

1. Inspect existing project assets with `asset_list`.
2. Upload generated or local images directly into the project using `asset_upsert_image`:
   - **Local agents** (sharing filesystem with the server): pass `filePath` (absolute path to the `.png`/`.jpg`/`.webp`/`.svg` file). Avoids base64 token bloat.
   - **Remote agents**: pass `base64Data` (raw base64 or `data:image/...;base64,...`) with optional `sha256` checksum, OR pass `sourceUrl` (`http(s)://...`).
3. Use the returned `assetId` / `widgetProps` (`{ "asset": "<assetId>", "alt": "..." }`) directly in `image` widgets or Hero/Avatar blocks via `ui_upsert_screen` / `ui_upsert_block`. Both Studio Preview and 1-Click Publish automatically serve and bundle the uploaded asset.

## Inline Vector, 3D Models & Motion (`type: "svg"`, `asset_upsert_model`, `motionScript`)
- **Custom SVG (`type: "svg"`)**: Pass sanitized inline SVG in `props.markup` (with `currentColor`, `viewBox`, and optional `props.ariaLabel` / `props.domId`).
- **3D Models (`asset_upsert_model`)**: Upload `.glb`/`.gltf` assets and bind them in `motionScript` (`project_update_settings`) onto a container with `props.domId`.
- **Entrance & Scroll Motion (`motionScript`)**: Set `props.motion` (`fade-up`, `fade-in`, `scale-in`) with optional `props.motionDelay` / `props.motionDuration` on containers and SVG widgets. In `motionScript`, ALWAYS target real emitted selectors (`[data-motion]`, `#<domId>`, `[data-slot="card"]`, or explicit widget CSS classes) — NEVER invent unemitted attributes like `[data-reveal]`!
- **Mobile Overflow Safety**: On root/hero containers and wide UI mockups, always include `overflow-x-hidden` on outer wrappers and `w-full max-w-[...]` on mockups so 390px mobile viewports never clip or scroll horizontally.

## Data Binding Patterns (`Table`/`DataTable`, `Chart`, `Input`)
- **`Table` / `DataTable`**: Bind to a list variable using `props.source: "Sessions"` (unquoted variable name expression) instead of static `rows`. Set `props.columns` (e.g. `'["Kode","Gudang","Status"]'`) and `props.emptyMessage`.
- **`Chart`**: Bind to a list variable using `props.source: "Sessions"`, `props.labelField: "kode"`, `props.valueField: "itemSelisih"`, `props.chartType: "bar"` (`bar` | `line` | `area` | `pie` | `donut`), `props.title: '"Selisih per Sesi"'`.
- **`Input` / `Select` / `Textarea`**: Bind to a screen `local` or `clientVariable` using `props.variable: "LocalName"` or `"FormState.qty"`.

## Visual Self-Inspection (`ui_preview_screenshot`)
- After building screens, call `ui_preview_screenshot` (`projectId`, optional `screenId`, `viewport: "desktop"` | `"mobile"`) to render the live screen in headless Chrome and inspect the returned PNG for layout, contrast, chart rendering, and responsiveness before finishing.
