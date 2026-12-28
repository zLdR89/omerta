// Takes the store screenshots from the demo inside the app (synthetic data, no server).
// The browser version draws with the same code as the native apps, and Android's FLAG_SECURE
// would block screenshots on a device.
//
//   cd web && npm run build && cd ../mobile && ./tool/build_server_web.sh
//   go run ./cmd/omerta demo -addr 127.0.0.1:8081   (from the repository root)
//   (cd site && npm ci)                             (brings playwright-core)
//   CHROMIUM=/path/to/chrome node tool/store_screenshots.mjs http://127.0.0.1:8081 store/screenshots
import { mkdir } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(new URL('../../site/package.json', import.meta.url))('playwright-core');
const [base = 'http://127.0.0.1:8081', out = 'store/screenshots'] = process.argv.slice(2);

// Sizes the stores ask for: 6.9" iPhone, 13" iPad, Android phone and 10" tablet.
const devices = {
  iphone: { width: 440, height: 956, scale: 3, platform: 'iPhone' },
  ipad: { width: 1032, height: 1376, scale: 2, platform: 'iPad' },
  'android-phone': { width: 432, height: 864, scale: 2.5, platform: 'Linux armv8l' },
  'android-tablet': { width: 1280, height: 800, scale: 1.5, platform: 'Linux armv8l' },
};
const shots = [
  ['1-overview', '/', 'dark'],
  ['2-transactions', '/transactions', 'dark'],
  ['3-contracts', '/contracts', 'dark'],
  ['4-analytics', '/analytics', 'dark'],
  ['5-overview-light', '/', 'light'],
];

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM });
const jobs = [];
for (const [device, d] of Object.entries(devices))
  for (const lang of ['en', 'de'])
    for (const [name, route, theme] of shots) jobs.push({ device, d, lang, name, route, theme });

async function worker() {
  for (let j = jobs.shift(); j; j = jobs.shift()) {
    const page = await browser.newPage({
      viewport: { width: j.d.width, height: j.d.height },
      deviceScaleFactor: j.d.scale,
      hasTouch: true,
    });
    await page.addInitScript((platform) => {
      Object.defineProperty(navigator, 'platform', { get: () => platform });
    }, j.d.platform);
    await page.goto(`${base}/m/?demo=1&lang=${j.lang}&theme=${j.theme}#${j.route}`);
    await page.waitForSelector('flutter-view', { state: 'attached' });
    await page.waitForTimeout(5000); // charts and lists animate in
    await mkdir(`${out}/${j.device}/${j.lang}`, { recursive: true });
    await page.screenshot({ path: `${out}/${j.device}/${j.lang}/${j.name}.png` });
    await page.close();
  }
}
await Promise.all([worker(), worker(), worker()]);
await browser.close();
