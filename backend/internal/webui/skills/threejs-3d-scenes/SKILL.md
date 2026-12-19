---
name: threejs-3d-scenes
description: Builds modern, leak-free Three.js 3D scenes with studio PMREM/RoomEnvironment lighting, PBR physical materials, architectural beveled geometry, and strict GPU resource disposal. Use when creating interactive 3D canvases or WebGPU/WebGL visuals in Studio Motion Preview or exported React apps.
metadata:
  author: masih-awam
  version: "2.2.0"
---

# Three.js 3D Scenes (Studio-Grade Product Showcase & WebGPU/TSL)

> **Workspace Native Support**:
> - For Three.js scenes in Studio Motion Preview & 1-Click Publish, upload `.glb`/`.gltf` models via `asset_upsert_model` OR build procedural studio-grade scenes modularly in `asset_upsert_file` (`Scripts/` folder), mount onto a container with `props.domId`, and pass `motionScript` via `project_update_settings`.
> - Workspace injects via `libs`: `THREE` (`three@0.187.0`), `GLTFLoader`, `DRACOLoader`, `OrbitControls`, `RoomEnvironment`, `RoundedBoxGeometry`, `gsap`, `ScrollTrigger`, `Flip`, `SplitText`, `reducedMotion`, and `loadAsset(nameOrUrl)`.
> - **Dual Button Wiring Rule**: Every interactive 3D control button (`Assembled`, `Exploded`, `Finish`, `Acoustic Mode`) MUST have **both** `props.domId` (so `motionScript` updates the 3D scene immediately on click) **AND** `props.onClick` wired to a real `clientAction` updating Data state + showing feedback. Never leave buttons with `domId` alone!

## 0. Real `.glb` 3D Model First (Ban Blocky Primitive Cars/Products)

- **NEVER** build recognizable real-world objects (cars, bikes, engines, headphones, cameras, watches) out of crude `BoxGeometry`/`CylinderGeometry` blocks when an authentic CC0 / open-source `.glb` model exists!
- Search and download verified `.glb` models (e.g., Three.js official examples `ferrari.glb`, Khronos `glTF-Sample-Assets`, Poly Pizza CC0), upload via `asset_upsert_model(filePath, folderId)` into `Assets/Models/`, and load via `GLTFLoader` + `DRACOLoader` + `libs.loadAsset("model.glb")`:

```js
const { THREE, GLTFLoader, DRACOLoader } = libs;
const loader = new GLTFLoader();
if (DRACOLoader) {
  const draco = new DRACOLoader();
  draco.setDecoderPath("https://cdn.jsdelivr.net/npm/three@0.187.0/examples/jsm/libs/draco/gltf/");
  loader.setDRACOLoader(draco);
}
const modelUrl = libs.loadAsset("ferrari.glb");
loader.load(modelUrl, (gltf) => {
  const model = gltf.scene;
  // Traverse named sub-meshes (e.g. body, glass, wheel_fl/fr/rl/rr, trim) for PBR finishes, X-Ray & Exploded View
});
```

## 1. Studio Environment & Tone Mapping (CRITICAL for Dark Metals & Luxury Products)

Dark anodized metal, brushed bronze, glass, and stone look flat and dead without an environment map. **Always** use `RoomEnvironment` + `PMREMGenerator` + `ACESFilmicToneMapping`:

```js
const { THREE, OrbitControls, RoomEnvironment, RoundedBoxGeometry } = libs;

const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true, powerPreference: "high-performance" });
renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
renderer.setSize(width, height);
renderer.toneMapping = THREE.ACESFilmicToneMapping;
renderer.toneMappingExposure = 1.15;
renderer.shadowMap.enabled = true;
renderer.shadowMap.type = THREE.PCFSoftShadowMap;

if (RoomEnvironment) {
  const pmrem = new THREE.PMREMGenerator(renderer);
  const envTex = pmrem.fromScene(new RoomEnvironment(), 0.04).texture;
  scene.environment = envTex;
  scene.environmentIntensity = 0.85;
  pmrem.dispose();
}
```

- **3-Point Studio Lighting Rig** (always pair with `scene.environment`):
  1. **Warm Key Light** (`DirectionalLight(0xfff4e6, 2.2)`, `castShadow = true`, `shadow.bias = -0.0005`) at `(4, 6, 5)` to sculpt form and cast soft shadows.
  2. **Cool Fill Light** (`DirectionalLight(0xb8cbe0, 0.9)`) at `(-5, 2, 3)` to open dark shadows.
  3. **Rim / Back Light** (`DirectionalLight(0xffffff, 2.6)`) at `(-2, 4, -5)` — essential to carve bright metallic edges off dark backgrounds!

## 2. Dark Metal & PBR Material Craft (`MeshPhysicalMaterial`)

- **Never use pure `0x000000` black** — it absorbs 100% of light and looks like a flat silhouette. Use deep charcoal `0x16171a` to `0x222327` with `MeshPhysicalMaterial`:
  - Brushed anodized metal: `color: 0x1a1b1f, metalness: 0.92, roughness: 0.34, envMapIntensity: 1.4, clearcoat: 0.25, clearcoatRoughness: 0.2`
  - Brushed bronze/copper: `color: 0xc87a4b, metalness: 0.95, roughness: 0.26, envMapIntensity: 1.6, clearcoat: 0.3`
  - Honed mineral stone plinth: `color: 0x35322e, metalness: 0.05, roughness: 0.82`
- **Procedural Brushed Metal / Grain Texture**: Generate a subtle 256×256 `CanvasTexture` (`bumpMap` + `roughnessMap`) in JS so metallic/stone surfaces catch micro-highlights instead of looking like plastic primitives.

## 3. Architectural Geometry (Ban Crude Flat Box Stacks)

- **Never** build hero products from raw un-beveled `BoxGeometry` slabs alone!
- Use `RoundedBoxGeometry(w, h, d, 4, radius)` (from `libs.RoundedBoxGeometry`), `LatheGeometry` (for speaker waveguides, machined cones, and turned dials), `ExtrudeGeometry` with `bevelEnabled: true`, and instanced/chamfered louvres.
- Ground the hero object on a **soft radial contact shadow disc** (`PlaneGeometry` + radial `CanvasTexture` alpha map, `opacity: 0.55`) so it sits physically in space instead of floating in a void.
- Respect `libs.reducedMotion`: pause continuous `autoRotate` when `reducedMotion` is `true`, while still keeping OrbitControls drag + click transitions responsive.

## 4. Modern Custom React (`WebGPURenderer` & `three/tsl`)

When authoring standalone or exported React apps outside Studio `motionScript`:
- Prefer `WebGPURenderer` from `three/webgpu` (`await renderer.init()`) + `three/tsl` `MeshStandardNodeMaterial` with `uniform()` nodes.
- Pause `renderer.setAnimationLoop(null)` when off-screen (`IntersectionObserver`) or `document.hidden`.

## 5. Mandatory GPU Memory Disposal

JavaScript GC does **not** free GPU buffers. On React unmount, traverse and dispose every resource:

```ts
export function disposeScene(scene: THREE.Scene, renderer: { dispose: () => void }) {
  scene.traverse((obj) => {
    const mesh = obj as THREE.Mesh;
    if (mesh.geometry) mesh.geometry.dispose();
    if (mesh.material) {
      const mats = Array.isArray(mesh.material) ? mesh.material : [mesh.material];
      for (const mat of mats) {
        for (const val of Object.values(mat)) {
          if (val && typeof val === "object" && "isTexture" in val) {
            (val as THREE.Texture).dispose();
          }
        }
        mat.dispose();
      }
    }
  });
  renderer.dispose();
}
```
Also disconnect `ResizeObserver` and cancel the animation loop cleanly.

## 6. Interactive 3D Product & Educational Stage Standards

For automotive, mechanical, or hardware anatomy showcases, elevate the 3D viewport from a passive viewer into an interactive studio:

1. **3D Anchored Hotspots (Screen-Projected Pins)**:
   - Mount an `inset: 0; pointer-events: none` overlay inside the canvas container and project world-space anchor coordinates (`anchor.clone().addScaledVector(explodeDelta, explodeProgress).project(camera)`) each frame so callout pins track parts smoothly during orbit and explode transitions.
   - Sync hotspot clicks with the Workspace Inspector (`#btn-part-<key>.click()`) and highlight the active pin using `hsl(var(--primary))`.
2. **Camera Presets + Smooth Fly-To + Assembly Sequence Timeline**:
   - Provide translucent HUD camera preset pills (`Iso`, `Front`, `Side`, `Top`, `Reset`) and GSAP-tweened `camera.position` + `controls.target` fly-to when inspecting any subsystem.
   - Pair an interactive **Explode Scrubber (`0–100%`)** with a **Step-by-Step Assembly Timeline** (`Prev`, `Play / Pause`, `Next`) that advances through subsystems sequentially.
3. **Live Paint/Finish & Studio Lighting Presets**:
   - Offer live material/finish swatches (updating `MeshPhysicalMaterial.color` across Assembled, Exploded, and X-Ray states) and lighting presets (`Studio`, `Showroom`, `Blueprint`) adjusting exposure, `environmentIntensity`, and rig lights.
   - Always bind floating HUD chrome to design-system CSS tokens (`hsl(var(--card) / 0.84)`, `hsl(var(--border))`, `hsl(var(--foreground))`, `hsl(var(--primary))`) so light/dark themes remain consistent.
4. **Interactive Educational Quiz / Guided Inspection**:
   - For educational or training apps, include a toggleable **Quiz Mode** inside the stage HUD that prompts the user to locate subsystems directly on the 3D model (via raycasted mesh or hotspot pin), tracking score, instant feedback/hints, and camera focus on correct answers.
