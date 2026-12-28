#!/usr/bin/env node
/**
 * Visual / DOM verification of the built landing page (`site/dist/`) in headless Chromium.
 *
 * For every viewport (375, 768, 1024, 1280, 1440) x theme (dark, light) it asserts:
 *   - zero console errors and zero uncaught page errors,
 *   - zero requests leaving the local origin (no third-party calls at runtime),
 *   - zero failed requests and zero broken images (every feature tab is activated),
 *   - zero horizontal overflow,
 *   - the support section is linked from the menu and the footer, and the small-screen menu opens and closes,
 *   - the theme toggle switches the root class and swaps theme-aware screenshots.
 *
 * Usage (from `site/`): npm run build && npm run verify:dom
 * Optional: SCREENSHOT_DIR=/some/tmp/dir writes full-page screenshots for manual review.
 *           CHROMIUM_PATH=/path/to/chrome overrides the Playwright browser cache lookup.
 */
import { createReadStream, existsSync, mkdirSync, readdirSync, statSync } from 'node:fs';
import { createServer } from 'node:http';
import { homedir } from 'node:os';
import { dirname, extname, join, normalize, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const DIST = resolve(dirname(fileURLToPath(import.meta.url)), '..', 'dist');
const VIEWPORTS = [
  { width: 375, height: 812 },
  { width: 768, height: 1024 },
  { width: 1024, height: 768 },
  { width: 1280, height: 800 },
  { width: 1440, height: 900 },
];
const THEMES = ['dark', 'light'];
const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.webmanifest': 'application/manifest+json; charset=utf-8',
  '.wasm': 'application/wasm',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.webp': 'image/webp',
  '.woff2': 'font/woff2',
  '.woff': 'font/woff',
  '.ttf': 'font/ttf',
  '.otf': 'font/otf',
};

function findChromium() {
  if (process.env.CHROMIUM_PATH) return process.env.CHROMIUM_PATH;
  const cache = process.env.PLAYWRIGHT_BROWSERS_PATH || join(homedir(), '.cache', 'ms-playwright');
  if (!existsSync(cache)) return undefined;
  const dirs = readdirSync(cache)
    .filter((d) => /^chromium-\d+$/.test(d))
    .sort((a, b) => Number(b.split('-')[1]) - Number(a.split('-')[1]));
  for (const d of dirs) {
    for (const rel of ['chrome-linux64/chrome', 'chrome-linux/chrome', 'chrome-mac/Chromium.app/Contents/MacOS/Chromium']) {
      if (existsSync(join(cache, d, rel))) return join(cache, d, rel);
    }
  }
  return undefined;
}

function serveDist() {
  const server = createServer((req, res) => {
    const urlPath = decodeURIComponent((req.url || '/').split('?')[0]);
    let file = normalize(join(DIST, urlPath));
    if (!file.startsWith(DIST)) {
      res.writeHead(403).end();
      return;
    }
    if (existsSync(file) && statSync(file).isDirectory()) file = join(file, 'index.html');
    if (!existsSync(file)) {
      res.writeHead(404).end('not found');
      return;
    }
    res.writeHead(200, { 'Content-Type': MIME[extname(file)] || 'application/octet-stream' });
    if (req.method === 'HEAD') {
      res.end();
      return;
    }
    createReadStream(file).pipe(res);
  });
  return new Promise((ok) => server.listen(0, '127.0.0.1', () => ok(server)));
}

async function checkImages(page) {
  return page.evaluate(async () => {
    const broken = [];
    for (const img of Array.from(document.images)) {
      const style = getComputedStyle(img);
      const visible = style.display !== 'none' && img.offsetParent !== null;
      if (!visible) continue;
      img.loading = 'eager';
      if (!img.complete) {
        await new Promise((r) => {
          img.addEventListener('load', r, { once: true });
          img.addEventListener('error', r, { once: true });
          setTimeout(r, 5000);
        });
      }
      if (img.naturalWidth === 0) broken.push(img.getAttribute('src'));
    }
    return broken;
  });
}

const LOCALES = [
  { lang: 'en', path: '/', switchTo: 'de' },
  { lang: 'de', path: '/de/', switchTo: 'en' },
];

async function main() {
  if (!existsSync(join(DIST, 'index.html'))) {
    console.error('verify-dom: dist/index.html missing — run "npm run build" first.');
    process.exit(1);
  }
  const server = await serveDist();
  const origin = `http://127.0.0.1:${server.address().port}`;
  const shotDir = process.env.SCREENSHOT_DIR;
  if (shotDir) mkdirSync(shotDir, { recursive: true });

  const browser = await chromium.launch({ headless: true, executablePath: findChromium() });
  const failures = [];
  let checks = 0;

  try {
    for (const locale of LOCALES) {
    for (const theme of THEMES) {
      for (const viewport of VIEWPORTS) {
        const label = `${locale.lang}/${theme}@${viewport.width}`;
        const context = await browser.newContext({ viewport, deviceScaleFactor: 1, colorScheme: theme });
        const page = await context.newPage();
        const errors = [];
        page.on('console', (msg) => msg.type() === 'error' && errors.push(`console: ${msg.text()}`));
        page.on('pageerror', (err) => errors.push(`pageerror: ${err.message}`));
        page.on('requestfailed', (req) => errors.push(`requestfailed: ${req.url()}`));
        page.on('response', (res) => res.status() >= 400 && errors.push(`HTTP ${res.status()}: ${res.url()}`));
        page.on('request', (req) => {
          const url = req.url();
          if (!url.startsWith(origin) && !url.startsWith('data:')) errors.push(`third-party request: ${url}`);
        });

        await page.goto(`${origin}${locale.path}`, { waitUntil: 'networkidle' });
        await page.evaluate(() => document.fonts.ready);

        const lang = await page.evaluate(() => document.documentElement.lang);
        if (lang !== locale.lang) errors.push(`html lang is "${lang}", expected "${locale.lang}"`);

        const isDark = await page.evaluate(() => document.documentElement.classList.contains('dark'));
        if (isDark !== (theme === 'dark')) errors.push(`initial theme mismatch (prefers-color-scheme: ${theme})`);

        // Walk every feature tab so each theme-aware screenshot is loaded and checked.
        const tabs = await page.locator('[data-tabs="features"] [role="tab"]').all();
        for (const tab of tabs) {
          await tab.click();
          const panelId = await tab.getAttribute('aria-controls');
          await page.locator(`#${panelId}`).scrollIntoViewIfNeeded();
          const hidden = await page.locator(`#${panelId}`).evaluate((el) => el.hidden);
          if (hidden) errors.push(`tab ${panelId} did not activate`);
          errors.push(...(await checkImages(page)).map((src) => `broken image: ${src}`));
        }
        for (const tab of await page.locator('[data-tabs="quickstart"] [role="tab"]').all()) {
          await tab.click();
        }

        // Scroll through the page to trigger lazy content, then measure overflow.
        await page.evaluate(async () => {
          for (let y = 0; y < document.body.scrollHeight; y += 600) {
            window.scrollTo(0, y);
            await new Promise((r) => setTimeout(r, 30));
          }
          window.scrollTo(0, 0);
        });
        errors.push(...(await checkImages(page)).map((src) => `broken image: ${src}`));
        const overflow = await page.evaluate(() => {
          const width = document.documentElement.clientWidth;
          const offenders = Array.from(document.querySelectorAll('body *'))
            .filter((el) => {
              const r = el.getBoundingClientRect();
              if (r.width === 0 || r.right <= width + 1) return false;
              // Content of the closed menu is not rendered and has no meaningful position.
              if (!el.checkVisibility()) return false;
              // Ignore content inside intentionally horizontally-scrollable containers.
              for (let p = el.parentElement; p && p !== document.body && p !== document.documentElement; p = p.parentElement) {
                const ox = getComputedStyle(p).overflowX;
                if (ox === 'auto' || ox === 'scroll' || ox === 'hidden' || ox === 'clip') return false;
              }
              return true;
            })
            .slice(0, 5)
            .map((el) => `${el.tagName.toLowerCase()}.${String(el.className).slice(0, 60)}`);
          return { scrollWidth: document.documentElement.scrollWidth, width, offenders };
        });
        if (overflow.scrollWidth > overflow.width || overflow.offenders.length > 0) {
          errors.push(`horizontal overflow: scrollWidth=${overflow.scrollWidth} > ${overflow.width} ${overflow.offenders.join(', ')}`);
        }

        if (shotDir) {
          for (const tab of tabs.slice(0, 1)) await tab.click();
          await page.screenshot({ path: join(shotDir, `site-${label.replace('/', '-')}.png`), fullPage: true });
        }

        // The support link must be reachable from the menu (collapsed below lg) and the footer.
        const menu = page.locator('#site-menu');
        const collapsed = await menu.isVisible();
        if (collapsed) {
          await menu.locator('summary').click();
          const fits = await menu.locator('nav').evaluate((el) => {
            const r = el.getBoundingClientRect();
            return r.left >= 0 && r.right <= document.documentElement.clientWidth && r.bottom <= window.innerHeight;
          });
          if (!fits) errors.push('open menu does not fit the viewport');
        }
        await page.locator('header a[href="#support"]:visible').click();
        if ((await page.evaluate(() => location.hash)) !== '#support') errors.push('menu link did not open #support');
        if (collapsed && (await menu.evaluate((el) => el.open))) errors.push('menu stayed open after choosing a link');
        if (!(await page.locator('footer a[href="#support"]').isVisible())) errors.push('footer support link missing');

        // Theme toggle round-trip (inside the menu on phones).
        if (!(await page.locator('#theme-toggle').isVisible())) await menu.locator('summary').click();
        await page.locator('[data-theme-toggle]:visible').click();
        const toggled = await page.evaluate(() => document.documentElement.classList.contains('dark'));
        if (toggled === isDark) errors.push('theme toggle did not switch theme');
        const stored = await page.evaluate(() => localStorage.getItem('omerta.site.theme'));
        if (stored !== (toggled ? 'dark' : 'light')) errors.push('theme toggle did not persist choice');
        errors.push(...(await checkImages(page)).map((src) => `broken image after toggle: ${src}`));
        const heroSrc = await page.evaluate(() => document.querySelector('picture img')?.currentSrc || '');
        const expected = toggled ? 'dashboard-dark' : 'dashboard-light';
        if (!heroSrc.includes(expected)) errors.push(`hero screenshot did not follow theme (got ${heroSrc})`);
        const cookies = await context.cookies();
        if (cookies.length > 0) errors.push(`cookies set: ${cookies.map((c) => c.name).join(', ')}`);

        // Language switch must lead to the other locale's page.
        await page.evaluate(() => window.scrollTo(0, 0));
        // Leaving the page aborts in-flight image loads; those are not page errors.
        page.removeAllListeners('requestfailed');
        await Promise.all([page.waitForLoadState('load'), page.locator('[data-lang-switch]').click()]);
        await page.waitForFunction((expected) => document.documentElement.lang === expected, locale.switchTo, { timeout: 5000 }).catch(() => {
          errors.push(`language switch did not open the "${locale.switchTo}" page`);
        });

        checks += 1;
        if (errors.length > 0) failures.push(...errors.map((e) => `[${label}] ${e}`));
        console.log(`${errors.length === 0 ? 'ok  ' : 'FAIL'} ${label}`);
        await context.close();
      }
    }
    }
  } finally {
    await browser.close();
    server.close();
  }

  if (failures.length > 0) {
    console.error(`verify-dom: FAILED (${failures.length} issue(s))`);
    for (const f of failures) console.error(`  - ${f}`);
    process.exit(1);
  }
  console.log(`verify-dom: OK — ${checks} locale/viewport/theme combinations: 0 console errors, 0 broken images, 0 overflow, 0 third-party requests, 0 cookies.`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
