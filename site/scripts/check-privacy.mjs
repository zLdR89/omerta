#!/usr/bin/env node
/**
 * Static privacy gate for the built landing page (`site/dist/`).
 *
 * Fails when the bundle contains:
 *   - any known third-party font / CDN / analytics / tracker host,
 *   - any absolute http(s) URL loaded as a sub-resource (script, stylesheet, image, font, media, CSS url()/@import),
 *   - private-network addresses, internal TLDs (.lan, .internal, .home.arpa), local home-directory paths,
 *     and any extra entries from SITE_PRIVACY_DENYLIST.
 * Plain outbound navigation links (<a href>) to the configured repository / demo are allowed.
 */
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const DIST = resolve(dirname(fileURLToPath(import.meta.url)), '..', 'dist');
const TEXT_EXT = /\.(html|css|js|mjs|json|svg|txt|xml|webmanifest)$/i;

const FORBIDDEN = [
  'fonts.googleapis.com',
  'fonts.gstatic.com',
  'googletagmanager',
  'google-analytics',
  'googlesyndication',
  'doubleclick.net',
  'unpkg.com',
  'jsdelivr',
  'cdnjs.cloudflare.com',
  'cdn.tailwindcss.com',
  'use.typekit.net',
  'plausible.io',
  'cloudflareinsights',
  'hotjar',
  'segment.io',
  'mixpanel',
  'facebook.net',
  'connect.facebook',
  'matomo',
  'umami',
  'sentry.io',
];

/**
 * Generic private-network patterns. Operators can append their own private hostnames or paths without
 * committing them via SITE_PRIVACY_DENYLIST="corp.example,/home/me/" (comma-separated, case-insensitive).
 */
const escapeRegExp = (value) => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const INTERNAL = [
  /\b(?:192\.168|10\.\d{1,3}|172\.(?:1[6-9]|2\d|3[01]))\.\d{1,3}\.\d{1,3}\b/,
  /\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:lan|intranet|internal|home\.arpa)\b/i,
  /\/(?:home|Users)\/[A-Za-z0-9._-]+\//,
  ...(process.env.SITE_PRIVACY_DENYLIST || '')
    .split(',')
    .map((entry) => entry.trim())
    .filter(Boolean)
    .map((entry) => new RegExp(escapeRegExp(entry), 'i')),
];

/** Namespace identifiers are not network requests. */
const NAMESPACE_ALLOW = /^https?:\/\/www\.w3\.org\//i;

const SUBRESOURCE_PATTERNS = [
  /<script\b[^>]*\bsrc\s*=\s*["']([^"']+)["']/gi,
  /<link\b[^>]*\bhref\s*=\s*["']([^"']+)["']/gi,
  /<(?:img|source|video|audio|iframe|embed|track)\b[^>]*\bsrcs?e?t?\s*=\s*["']([^"']+)["']/gi,
  /url\(\s*["']?([^"')]+)["']?\s*\)/gi,
  /@import\s+["']([^"']+)["']/gi,
  /\bimport\s*\(\s*["'](https?:[^"']+)["']\s*\)/gi,
  /\bfetch\s*\(\s*["'](https?:[^"']+)["']/gi,
];

function walk(dir) {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    return statSync(full).isDirectory() ? walk(full) : [full];
  });
}

const problems = [];
let scanned = 0;

for (const file of walk(DIST)) {
  if (!TEXT_EXT.test(file)) continue;
  scanned += 1;
  const rel = relative(DIST, file);
  const text = readFileSync(file, 'utf8');
  const lower = text.toLowerCase();

  for (const host of FORBIDDEN) {
    if (lower.includes(host)) problems.push(`${rel}: forbidden third-party host "${host}"`);
  }
  for (const re of INTERNAL) {
    const hit = text.match(re);
    if (hit) problems.push(`${rel}: internal reference "${hit[0]}"`);
  }
  for (const pattern of SUBRESOURCE_PATTERNS) {
    for (const match of text.matchAll(pattern)) {
      const url = match[1].trim();
      if (/^(?:https?:)?\/\//i.test(url) && !NAMESPACE_ALLOW.test(url)) {
        // <link rel="canonical"> and <link rel="alternate" hreflang> are metadata, not requests.
        if (/rel\s*=\s*["'](?:canonical|alternate)["']/i.test(match[0])) continue;
        problems.push(`${rel}: external sub-resource "${url}"`);
      }
    }
  }
  // og:image / twitter:image must be self-hosted.
  for (const match of text.matchAll(/<meta\b[^>]*(?:og:image|twitter:image)["'][^>]*content\s*=\s*["']([^"']+)["']/gi)) {
    const url = match[1];
    const siteUrl = (process.env.VITE_SITE_URL || '').replace(/\/+$/, '');
    if (/^https?:\/\//i.test(url) && !(siteUrl && url.startsWith(`${siteUrl}/`))) {
      problems.push(`${rel}: social image points to an external URL "${url}"`);
    }
  }
  if (/document\.cookie/.test(text)) problems.push(`${rel}: touches document.cookie`);
}

if (scanned === 0) {
  console.error(`check-privacy: no files found in ${DIST} — run "npm run build" first.`);
  process.exit(1);
}

if (problems.length > 0) {
  console.error(`check-privacy: FAILED (${problems.length} issue(s))`);
  for (const p of problems) console.error(`  - ${p}`);
  process.exit(1);
}

console.log(`check-privacy: OK — ${scanned} files scanned, zero third-party sub-resources, trackers, cookies or internal references.`);
