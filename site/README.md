# Omerta Landing Page (`site/`)

Static, zero-tracker landing page for Omerta. Vite + TypeScript + Tailwind CSS v4, built into a plain static bundle in `site/dist/` — no backend, no cookies, no analytics, no third-party requests.

- **Design tokens:** imported 1:1 from the Web UI (`../web/src/styles/brandkit/*` + `../web/src/styles/brand-overrides.css`, Vault Brass `#D4AE61` dark / `#8A651C` light).
- **Fonts:** `Plus Jakarta Sans` + `JetBrains Mono`, self-hosted via `@fontsource/*` (Latin subset).
- **Icons:** Lucide icons rendered to inline SVG at build time (zero runtime icon JS).
- **Themes:** Vault Brass dark by default, light mode via header toggle, respects `prefers-color-scheme` until the visitor chooses (persisted in `localStorage` only).

## Commands

```bash
make site-install   # npm ci
make site-check     # npm audit --audit-level=moderate && tsc --noEmit
make site-build     # vite build -> site/dist/ + zero-external-URL privacy gate
make site-verify    # site-build + headless Chromium DOM/visual verification
```

Or directly inside `site/`: `npm run dev`, `npm run build`, `npm run check:privacy`, `npm run verify:dom`.

## Build-Time Configuration

All links are injected at build time with clean defaults, so forks and mirrors work out of the box (see `.env.example`):

| Variable | Default | Used for |
| --- | --- | --- |
| `VITE_DEMO_URL` | `#quickstart` | "Launch Live Demo" buttons (public sandboxed demo once available) |
| `VITE_REPO_URL` | `https://github.com/zLdR89/omerta` | GitHub links, release downloads, policy/spec links |
| `VITE_GHCR_IMAGE` | `ghcr.io/zldr89/omerta` | Docker quickstart snippet |
| `VITE_DOCS_URL` | `<repo>/blob/main/docs/quickstart.md` | Quickstart guide links |
| `VITE_KOFI_URL` | `https://ko-fi.com/RedleZ` | Ko-fi button in the support section |
| `VITE_SPONSORS_URL` | `https://github.com/sponsors/zLdR89` | GitHub Sponsors button in the support section |
| `VITE_IMPRINT_NAME`, `_STREET`, `_CITY`, `_EMAIL` | _(empty)_ | Legal details of the site operator. Set all four to build `imprint.html` and `privacy.html` and link them in the footer; without them neither exists. `privacy.html` describes hosting on GitHub Pages: adapt it when you host elsewhere |
| `VITE_IMPRINT_VAT_ID` | _(empty)_ | Optional VAT ID on the imprint |
| `VITE_SITE_URL` | _(empty)_ | Optional absolute site URL for `<link rel="canonical">` and absolute OpenGraph image URLs |

```bash
VITE_DEMO_URL=https://demo.example.org VITE_SITE_URL=https://omerta.example.org npm run build
```

The bundle uses a relative base (`./`), so `dist/` can be served from GitHub Pages sub-paths, Cloudflare Pages, or any static Nginx/Caddy host.

## Languages (English + German)

`index.html` is the single English source. At build time the `omerta-site-de` plugin (`vite.config.ts`) renders `dist/de/index.html` from it by applying the fragment pairs in [`i18n/de.ts`](i18n/de.ts), rewriting relative URLs one level deeper and flipping the header language switch (`data-lang-switch`). Both pages carry `hreflang` alternates; with `VITE_SITE_URL` set they also get per-language canonical URLs.

- Every English fragment in `i18n/de.ts` must still occur in the rendered page, otherwise the build fails. After changing English copy, update the matching pair.
- New English text is not detected automatically: add a pair for it, then check the German page (`npm run verify:dom` also checks `/de/`).
- The few strings set from JavaScript (copy button, theme toggle label) live in `src/i18n.ts`.
- The app UI in the screenshots and the journey card's technical labels stay English on purpose; the repository and docs are English only.

## Verification

- `npm run check:privacy` fails the build if `dist/` references Google Fonts, CDNs (`unpkg`, `jsdelivr`, …), analytics/trackers, cookies, private hostnames or LAN addresses, or loads any absolute-URL sub-resource.
- `npm run verify:dom` serves `dist/` on a random localhost port and checks every viewport (`375`, `768`, `1024`, `1280`, `1440`) in dark and light mode for console errors, broken images, horizontal overflow, third-party requests, cookies, tab switching and theme toggling. Set `SCREENSHOT_DIR=/tmp/omerta-site-shots` to save full-page screenshots for review.

Both scripts use `playwright-core` with a locally installed Chromium (Playwright browser cache, or `CHROMIUM_PATH=/path/to/chrome`).

## Screenshots (`public/media/`)

All screenshots are captured from the deterministic synthetic demo ([ADR-0001](../docs/adr/0001-deterministic-demo-parity.md)) — never from real data:

```bash
# 1. Isolated, sandboxed demo on a separate port with a throwaway database
./bin/omerta demo --addr 127.0.0.1:8082 --db /tmp/omerta-site-capture.db --reset --sandbox --clean-ui

# 2. Capture desktop 1440x900 (dark + light) and mobile 390px (dark) -> WebP + 1200x630 OpenGraph JPEG
cd site && npm run capture

# 3. Stop the demo server, then remove the throwaway database
rm -f /tmp/omerta-site-capture.db /tmp/omerta-site-capture.db-shm /tmp/omerta-site-capture.db-wal
```

The capture script needs `ffmpeg` with `libwebp` on `PATH` (or `FFMPEG_PATH`). The mobile capture frames the KPI area below the sticky app header, because the `v0.2.0` app header overflows at 390px.
