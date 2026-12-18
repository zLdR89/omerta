# Omerta Brand Assets

Minimalist vector identity (*The Silent Vault*) for **Omerta** — built on pure geometric SVG (`viewBox="0 0 512 512"`).

## Color Palette (Vault Brass)

| Token | Dark Mode | Light Mode | HSL Triplet (Dark / Light) |
|---|---|---|---|
| Background / Icon Surface | `#0B0E19` | `#F8FAFC` | `225 39% 7%` / `210 40% 98%` |
| Primary Ink (Outer Vault Ring) | `#E5E3ED` | `#1A1D1F` | `252 20% 91%` / `200 9% 11%` |
| Brand Accent (Inner Tumbler) | `#D4AE61` | `#8A651C` | `40 57% 61%` / `40 66% 33%` |

- Contrast ratios: **9.2:1** (`#D4AE61` on `#0B0E19`) and **5.3:1** (`#8A651C` on `#FFFFFF`).
- Typography: `Plus Jakarta Sans` (display/wordmark), `JetBrains Mono` (tabular financial figures).

## Asset Inventory

| File | Purpose |
|---|---|
| `docs/logo.svg` | Primary app icon (dark squircle) for GitHub & Proxmox Helper-Scripts (`deploy/proxmox/json/omerta.json`) |
| `docs/wordmark.svg` | Horizontal wordmark (`[Icon] Omerta`), adapts automatically via `prefers-color-scheme` |
| `docs/brand/icon.svg` | Vector app icon (`512×512`, rounded squircle) |
| `docs/brand/favicon.svg` | Vector browser favicon (`512×512`, legible down to `16×16`) |
| `docs/brand/icon-maskable.svg` | Full-bleed maskable icon with mark inside the 80% safe circle |
| `docs/brand/mark-dark.svg` | Transparent geometric mark for dark backgrounds |
| `docs/brand/mark-light.svg` | Transparent geometric mark for light backgrounds |
| `docs/brand/wordmark-dark.svg` | Static horizontal wordmark for dark backgrounds |
| `docs/brand/wordmark-light.svg` | Static horizontal wordmark for light backgrounds |
| `docs/brand/apple-touch-icon-180.png` | iOS Home Screen icon (`180×180`, full-bleed `#0B0E19`) |
| `docs/brand/icon-192.png` | PWA manifest icon (`192×192`, `purpose: "any"`) |
| `docs/brand/icon-512.png` | PWA splash / store icon (`512×512`, `purpose: "any"`) |
| `docs/brand/icon-maskable-192.png` | PWA adaptive icon (`192×192`, `purpose: "maskable"`) |
| `docs/brand/icon-maskable-512.png` | PWA adaptive icon (`512×512`, `purpose: "maskable"`) |
