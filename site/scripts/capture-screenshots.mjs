#!/usr/bin/env node
/**
 * Reproducible landing-page screenshot pipeline (ADR-0001: deterministic synthetic demo data only).
 *
 * 1. Start an isolated, sandboxed demo instance (never a production database or the shared demo port):
 *      ./bin/omerta demo --addr 127.0.0.1:8082 --db /tmp/omerta-site-capture.db --reset --sandbox --clean-ui
 *    and build the app demo, which the phone preview is taken from: make site-app-demo
 * 2. Run from `site/`:
 *      npm run capture
 * 3. Stop the demo server and remove /tmp/omerta-site-capture.db* afterwards.
 *
 * Output: optimized WebP screenshots + a 1200x630 OpenGraph JPEG in `site/public/media/`.
 *
 * Environment:
 *   OMERTA_CAPTURE_URL   Base URL of the demo instance (default http://127.0.0.1:8082)
 *   CHROMIUM_PATH        Optional Chromium/Chrome executable (default: Playwright browser cache)
 *   FFMPEG_PATH          Optional ffmpeg executable with libwebp (default: `ffmpeg` on PATH)
 */
import { execFileSync } from 'node:child_process';
import { existsSync, mkdtempSync, readdirSync, rmSync, statSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const BASE_URL = (process.env.OMERTA_CAPTURE_URL || 'http://127.0.0.1:8082').replace(/\/+$/, '');
const FFMPEG = process.env.FFMPEG_PATH || 'ffmpeg';
const OUT_DIR = resolve(dirname(fileURLToPath(import.meta.url)), '..', 'public', 'media');
const BUSINESS_WORKSPACE = 'Nordic Studio UG';

const DESKTOP = { width: 1440, height: 900, deviceScaleFactor: 2 };
// The app area of the phone frame on the landing page.
const MOBILE = { width: 374, height: 760 };
const APP_DEMO = resolve(dirname(fileURLToPath(import.meta.url)), '..', 'public', 'app-demo');

/** Views to capture. `prepare` runs after navigation and may interact or scroll. */
const VIEWS = [
  { name: 'dashboard', path: '/', workspace: 'Personal' },
  {
    name: 'fx-networth',
    path: '/',
    workspace: BUSINESS_WORKSPACE,
    prepare: async (page) => {
      await scrollTextIntoView(page, /net worth/i);
    },
  },
  { name: 'transactions', path: '/transactions', workspace: 'Personal' },
  { name: 'contracts', path: '/contracts', workspace: 'Personal' },
  {
    name: 'notifications',
    path: '/settings/notifications',
    workspace: 'Personal',
    prepare: async (page) => {
      const preview = page.getByRole('button', { name: /preview digest/i }).first();
      if ((await preview.count()) > 0) {
        await preview.scrollIntoViewIfNeeded();
        await preview.click();
        await page.waitForTimeout(800);
        await scrollTextIntoView(page, /digest/i, 'start');
      }
    },
  },
  { name: 'ai-mcp', path: '/settings/ai', workspace: 'Personal' },
];

function findChromium() {
  if (process.env.CHROMIUM_PATH) return process.env.CHROMIUM_PATH;
  const cache = process.env.PLAYWRIGHT_BROWSERS_PATH || join(homedir(), '.cache', 'ms-playwright');
  if (!existsSync(cache)) return undefined;
  const candidates = readdirSync(cache)
    .filter((dir) => /^chromium-\d+$/.test(dir))
    .sort((a, b) => Number(b.split('-')[1]) - Number(a.split('-')[1]));
  for (const dir of candidates) {
    for (const rel of ['chrome-linux64/chrome', 'chrome-linux/chrome', 'chrome-mac/Chromium.app/Contents/MacOS/Chromium']) {
      const exe = join(cache, dir, rel);
      if (existsSync(exe)) return exe;
    }
  }
  return undefined;
}

async function scrollTextIntoView(page, pattern, block = 'center') {
  await page.evaluate(
    ({ source, flags, block: where }) => {
      const re = new RegExp(source, flags);
      const nodes = Array.from(document.querySelectorAll('main h1, main h2, main h3, main p, main span'));
      const hit = nodes.find((el) => re.test(el.textContent || '') && el.getBoundingClientRect().height > 0);
      hit?.scrollIntoView({ block: where });
    },
    { source: pattern.source, flags: pattern.flags, block },
  );
  await page.waitForTimeout(400);
}

async function demoLogin(context) {
  const res = await context.request.post(`${BASE_URL}/api/v1/auth/demo-login`, {
    headers: { Origin: BASE_URL },
  });
  if (!res.ok()) throw new Error(`demo-login failed: HTTP ${res.status()} — is the demo server running at ${BASE_URL}?`);
  const ws = await context.request.get(`${BASE_URL}/api/v1/workspaces`);
  if (!ws.ok()) throw new Error(`listing workspaces failed: HTTP ${ws.status()}`);
  const body = await ws.json();
  return Object.fromEntries((body.workspaces || []).map((w) => [w.name, w.id]));
}

async function newSession(browser, viewport, theme) {
  const context = await browser.newContext({
    viewport: { width: viewport.width, height: viewport.height },
    deviceScaleFactor: viewport.deviceScaleFactor,
    colorScheme: theme,
    reducedMotion: 'reduce',
    locale: 'en-US',
  });
  const workspaces = await demoLogin(context);
  return { context, workspaces };
}

async function captureView(context, workspaces, view, theme, file) {
  const workspaceId = workspaces[view.workspace];
  if (!workspaceId) throw new Error(`Workspace "${view.workspace}" not found in demo data`);
  const page = await context.newPage();
  await page.addInitScript(
    ({ theme: t, ws }) => {
      localStorage.setItem('omerta.theme', t);
      localStorage.setItem('omerta.lang', 'en');
      localStorage.setItem('omerta.workspace', ws);
    },
    { theme, ws: workspaceId },
  );
  await page.goto(`${BASE_URL}${view.path}`, { waitUntil: 'networkidle' });
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(600);
  if (view.prepare) await view.prepare(page);
  // Hide caret/scrollbars for crisp, stable captures.
  await page.addStyleTag({ content: '*{caret-color:transparent!important}::-webkit-scrollbar{display:none}' });
  await page.screenshot({ path: file, type: 'png' });
  await page.close();
}

/** Phone preview: the real app from the interactive demo build (`make site-app-demo`). */
async function captureApp(browser, file) {
  const context = await browser.newContext({ viewport: MOBILE, deviceScaleFactor: 2, hasTouch: true, reducedMotion: 'reduce' });
  // Served from disk through request interception, so no second server is needed.
  await context.route('http://app-demo.test/**', (route) => {
    const path = resolve(APP_DEMO, `.${decodeURIComponent(new URL(route.request().url()).pathname)}`);
    return path.startsWith(APP_DEMO) && existsSync(path) ? route.fulfill({ path }) : route.fulfill({ status: 404 });
  });
  const page = await context.newPage();
  await page.goto('http://app-demo.test/index.html?demo=1&embed=1&theme=dark&lang=en');
  await page.waitForSelector('flutter-view, flt-glass-pane', { state: 'attached' });
  await page.waitForTimeout(6000);
  await page.screenshot({ path: file, type: 'png' });
  await context.close();
}

function toWebp(png, webp, quality = 80, width = 0) {
  const scale = width > 0 ? ['-vf', `scale=${width}:-1:flags=lanczos`] : [];
  execFileSync(FFMPEG, ['-y', '-loglevel', 'error', '-i', png, ...scale, '-c:v', 'libwebp', '-quality', String(quality), '-compression_level', '6', webp]);
}

function toOgImage(png, jpg) {
  execFileSync(FFMPEG, ['-y', '-loglevel', 'error', '-i', png, '-vf', 'scale=1200:-1:flags=lanczos,crop=1200:630:0:0', '-q:v', '3', jpg]);
}

async function main() {
  const executablePath = findChromium();
  const browser = await chromium.launch({ headless: true, executablePath });
  const work = mkdtempSync(join(tmpdir(), 'omerta-capture-'));
  const outputs = [];
  try {
    for (const theme of ['dark', 'light']) {
      const { context, workspaces } = await newSession(browser, DESKTOP, theme);
      for (const view of VIEWS) {
        const png = join(work, `${view.name}-${theme}.png`);
        await captureView(context, workspaces, view, theme, png);
        const webp = join(OUT_DIR, `${view.name}-${theme}.webp`);
        toWebp(png, webp);
        // 1x variant for responsive `srcset` (served to non-retina and narrow viewports).
        const webpSmall = join(OUT_DIR, `${view.name}-${theme}-1440.webp`);
        toWebp(png, webpSmall, 80, 1440);
        outputs.push(webp, webpSmall);
        if (view.name === 'dashboard' && theme === 'dark') {
          const og = join(OUT_DIR, 'og-image.jpg');
          toOgImage(png, og);
          outputs.push(og);
        }
      }
      await context.close();
    }

    const mobilePng = join(work, 'dashboard-mobile-dark.png');
    await captureApp(browser, mobilePng);
    const mobileWebp = join(OUT_DIR, 'dashboard-mobile-dark.webp');
    toWebp(mobilePng, mobileWebp, 82);
    outputs.push(mobileWebp);
  } finally {
    await browser.close();
    rmSync(work, { recursive: true, force: true });
  }

  for (const file of outputs) {
    console.log(`${(statSync(file).size / 1024).toFixed(0).padStart(5)} KiB  ${file.slice(OUT_DIR.length + 1)}`);
  }
}

main().catch((err) => {
  console.error(err instanceof Error ? err.message : err);
  process.exit(1);
});
