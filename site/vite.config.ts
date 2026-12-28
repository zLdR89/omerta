import { defineConfig, loadEnv, type Plugin } from "vite";
import tailwindcss from "@tailwindcss/vite";
import { icons } from "lucide";
import { DE_TRANSLATIONS } from "./i18n/de";

/**
 * Build-time configuration with clean defaults so forks and mirrors work out of the box.
 * Override via environment variables, e.g. `VITE_DEMO_URL=https://demo.example.org npm run build`.
 */
const DEFAULT_REPO_URL = "https://github.com/zLdR89/omerta";
const DEFAULT_GHCR_IMAGE = "ghcr.io/zldr89/omerta";
const DEFAULT_DEMO_URL = "#live-demo";
const DEFAULT_KOFI_URL = "https://ko-fi.com/RedleZ";
const DEFAULT_SPONSORS_URL = "https://github.com/sponsors/zLdR89";

type IconNode = [string, Record<string, string | number>][];

function stripTrailingSlash(value: string): string {
  return value.replace(/\/+$/, "");
}

function escapeAttr(value: string): string {
  return value
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

function toPascalCase(name: string): string {
  return name
    .split("-")
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
}

/** Renders a Lucide icon node to an inline, accessible-hidden SVG string at build time (zero runtime JS). */
/** Brand marks are not part of Lucide; the GitHub mark below is the CC0 Simple Icons path. */
const BRAND_ICONS: Record<string, string> = {
  github:
    "M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12",
};

function renderIcon(name: string, className: string): string {
  const brandPath = BRAND_ICONS[name];
  if (brandPath) {
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false" class="${escapeAttr(className)}"><path d="${brandPath}"/></svg>`;
  }
  const node = (icons as unknown as Record<string, IconNode | undefined>)[
    toPascalCase(name)
  ];
  if (!node) {
    throw new Error(`Unknown Lucide icon "${name}" referenced in index.html`);
  }
  const children = node
    .map(([tag, attrs]) => {
      const attrString = Object.entries(attrs)
        .map(([key, value]) => `${key}="${escapeAttr(String(value))}"`)
        .join(" ");
      return `<${tag} ${attrString}/>`;
    })
    .join("");
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="${escapeAttr(className)}">${children}</svg>`;
}

interface Imprint {
  name: string;
  street: string;
  city: string;
  email: string;
  vatId: string;
}

/**
 * The operator's legal details come from the environment only, so the repository holds no personal data
 * and forks never publish someone else's imprint. Returns null when unset; a partial setup is an error.
 */
function readImprint(env: Record<string, string>): Imprint | null {
  const read = (key: string) => (env[`VITE_IMPRINT_${key}`] ?? "").trim();
  const imprint: Imprint = {
    name: read("NAME"),
    street: read("STREET"),
    city: read("CITY"),
    email: read("EMAIL"),
    vatId: read("VAT_ID"),
  };
  const { vatId, ...required } = imprint;
  const missing = Object.entries(required).filter(([, value]) => !value);
  if (missing.length === Object.keys(required).length && !vatId) return null;
  if (missing.length > 0) {
    throw new Error(
      `Incomplete imprint, also set: ${missing.map(([key]) => `VITE_IMPRINT_${key.toUpperCase()}`).join(", ")}`,
    );
  }
  return imprint;
}

function siteHtmlPlugin(
  replacements: Record<string, string>,
  canonicalTag: string,
  imprint: Imprint | null,
): Plugin {
  return {
    name: "omerta-site-html",
    transformIndexHtml: {
      order: "pre",
      handler(html) {
        let out = html.replace(
          /<i data-icon="([a-z0-9-]+)"(?: class="([^"]*)")?><\/i>/g,
          (_match, name: string, className?: string) =>
            renderIcon(name, className ?? "h-5 w-5"),
        );
        out = out.replace("<!--%%CANONICAL_TAG%%-->", canonicalTag);
        out = out.replace(
          "<!--%%IMPRINT_LINK%%-->",
          imprint
            ? '<li><a class="text-link hover:text-foreground" href="./imprint.html">Imprint</a></li><li><a class="text-link hover:text-foreground" href="./privacy.html">Privacy</a></li>'
            : "",
        );
        out = out.replace(
          "<!--%%IMPRINT_VAT%%-->",
          imprint?.vatId
            ? `<div><dt class="text-xs font-semibold tracking-wider text-primary uppercase">USt-IdNr. / VAT ID</dt><dd class="mt-2">${escapeAttr(imprint.vatId)}</dd></div>`
            : "",
        );
        for (const [key, value] of Object.entries(replacements)) {
          out = out.split(`%%${key}%%`).join(escapeAttr(value));
        }
        const leftover = out
          .replace("<!--%%ALTERNATE_TAGS%%-->", "")
          .match(/%%[A-Z_]+%%/);
        if (leftover) {
          throw new Error(
            `Unresolved site placeholder ${leftover[0]} in index.html`,
          );
        }
        return out;
      },
    },
  };
}

/** Preloads the above-the-fold font files (hashed by Vite) to avoid late font swaps and layout shift. */
function fontPreloadPlugin(patterns: RegExp[]): Plugin {
  return {
    name: "omerta-site-font-preload",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler(_html, ctx) {
        const files = Object.keys(ctx.bundle ?? {}).filter(
          (file) =>
            file.endsWith(".woff2") && patterns.some((re) => re.test(file)),
        );
        return files.map((file) => ({
          tag: "link",
          attrs: {
            rel: "preload",
            as: "font",
            type: "font/woff2",
            href: `./${file}`,
            crossorigin: "",
          },
          injectTo: "head" as const,
        }));
      },
    },
  };
}

/** Escapes a literal for RegExp use and lets any whitespace run match any whitespace run (HTML reflows). */
function flexiblePattern(text: string): RegExp {
  const escaped = text
    .trim()
    .replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
    .replace(/\s+/g, "\\s+");
  return new RegExp(escaped, "g");
}

/** Rewrites page-relative URLs of the root page so the copy works one directory deeper (`de/`). */
function rebaseOneLevelDeeper(html: string): string {
  return html
    .replace(/\b(src|href|content|data-demo-src)="\.\/(?!\.)/g, '$1="../')
    .replace(/\b(src|content)="(media|icons|assets)\//g, '$1="../$2/')
    .replace(
      /\bsrcset="([^"]*)"/g,
      (_m, value: string) =>
        `srcset="${value
          .split(",")
          .map((entry) => entry.trim())
          .map((entry) =>
            /^(?:https?:|\/|\.\.\/)/.test(entry)
              ? entry
              : `../${entry.replace(/^\.\//, "")}`,
          )
          .join(", ")}"`,
    );
}

/**
 * Emits `de/index.html` from the built English page. Every translation pair must match at least once,
 * so English copy edits fail the build until the German page is updated too (no silent drift).
 */
function germanPagePlugin(siteUrl: string): Plugin {
  return {
    name: "omerta-site-de",
    apply: "build",
    generateBundle: {
      order: "post",
      handler(_options, bundle) {
        const page = bundle["index.html"];
        if (!page || page.type !== "asset") {
          this.error("omerta-site-de: index.html missing from bundle");
        }
        let html = String(page.source);
        const missing: string[] = [];
        for (const [en, de] of DE_TRANSLATIONS) {
          const pattern = flexiblePattern(en);
          if (!pattern.test(html)) {
            missing.push(en);
            continue;
          }
          html = html.replace(flexiblePattern(en), () => de);
        }
        if (missing.length > 0) {
          this.error(
            `omerta-site-de: ${missing.length} English source string(s) not found; update i18n/de.ts:\n- ${missing.join("\n- ")}`,
          );
        }

        html = html.replace('<html lang="en"', '<html lang="de"');
        // Only present when an imprint is configured, so it cannot be a mandatory translation pair.
        html = html
          .replace(">Imprint</a>", ">Impressum</a>")
          .replace(">Privacy</a>", ">Datenschutz</a>");
        html = rebaseOneLevelDeeper(html);
        // Language switch: German page links back to English.
        html = html.replace(
          /<a\s+data-lang-switch\s+href="[^"]*"\s+hreflang="de"\s+lang="de"([\s\S]*?)aria-label="Deutsche Version"\s+title="Deutsche Version"([\s\S]*?)<span>DE<\/span>/,
          '<a data-lang-switch href="../" hreflang="en" lang="en"$1aria-label="English version" title="English version"$2<span>EN</span>',
        );
        if (!html.includes('hreflang="en" lang="en"')) {
          this.error("omerta-site-de: language switch not found in index.html");
        }
        if (siteUrl) {
          html = html.replace(
            `<link rel="canonical" href="${escapeAttr(`${siteUrl}/`)}" />`,
            `<link rel="canonical" href="${escapeAttr(`${siteUrl}/de/`)}" />`,
          );
        }
        this.emitFile({
          type: "asset",
          fileName: "de/index.html",
          source: html,
        });
      },
    },
  };
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "VITE_");
  const repoUrl = stripTrailingSlash(env.VITE_REPO_URL || DEFAULT_REPO_URL);
  const docsUrl = stripTrailingSlash(
    env.VITE_DOCS_URL || `${repoUrl}/blob/main/docs/quickstart.md`,
  );
  const demoUrl = env.VITE_DEMO_URL || DEFAULT_DEMO_URL;
  const ghcrImage = env.VITE_GHCR_IMAGE || DEFAULT_GHCR_IMAGE;
  const siteUrl = stripTrailingSlash(env.VITE_SITE_URL || "");
  const imprint = readImprint(env);
  const demoIsExternal = /^https?:\/\//.test(demoUrl);
  const alternateTags = [
    `<link rel="alternate" hreflang="en" href="${escapeAttr(siteUrl ? `${siteUrl}/` : "./")}" />`,
    `<link rel="alternate" hreflang="de" href="${escapeAttr(siteUrl ? `${siteUrl}/de/` : "./de/")}" />`,
    `<link rel="alternate" hreflang="x-default" href="${escapeAttr(siteUrl ? `${siteUrl}/` : "./")}" />`,
  ].join("\n    ");

  return {
    // Relative base so `dist/` works on GitHub Pages sub-paths, Cloudflare Pages, or any static server.
    base: "./",
    plugins: [
      tailwindcss(),
      fontPreloadPlugin([
        /plus-jakarta-sans-latin-400-normal/,
        /plus-jakarta-sans-latin-800-normal/,
      ]),
      siteHtmlPlugin(
        {
          REPO_URL: repoUrl,
          DOCS_URL: docsUrl,
          DEMO_URL: demoUrl,
          DEMO_TARGET: demoIsExternal ? "_blank" : "_self",
          GHCR_IMAGE: ghcrImage,
          SECURITY_URL: `${repoUrl}/blob/main/SECURITY.md`,
          OPENAPI_URL: `${repoUrl}/blob/main/api/openapi.yaml`,
          LICENSE_URL: `${repoUrl}/blob/main/LICENSE`,
          KOFI_URL: env.VITE_KOFI_URL || DEFAULT_KOFI_URL,
          SPONSORS_URL: env.VITE_SPONSORS_URL || DEFAULT_SPONSORS_URL,
          IMPRINT_NAME: imprint?.name ?? "",
          IMPRINT_STREET: imprint?.street ?? "",
          IMPRINT_CITY: imprint?.city ?? "",
          IMPRINT_EMAIL: imprint?.email ?? "",
          CHANGELOG_URL: `${repoUrl}/releases`,
          RELEASES_URL: `${repoUrl}/releases/latest/download`,
          OG_IMAGE: `${siteUrl ? `${siteUrl}/` : ""}media/og-image.jpg`,
        },
        siteUrl
          ? `<link rel="canonical" href="${escapeAttr(`${siteUrl}/`)}" />`
          : "",
        imprint,
      ),
      {
        // Injected after Vite's asset processing so relative hreflang URLs are not resolved as files.
        name: "omerta-site-alternates",
        transformIndexHtml: {
          order: "post",
          handler: (html: string) =>
            html.replace("<!--%%ALTERNATE_TAGS%%-->", alternateTags),
        },
      },
      germanPagePlugin(siteUrl),
    ],
    server: {
      port: 5180,
      // Design tokens are reused directly from the Web UI (`../web/src/styles`).
      fs: { allow: [".."] },
    },
    build: {
      outDir: "dist",
      emptyOutDir: true,
      sourcemap: false,
      target: "es2022",
      assetsInlineLimit: 0,
      rollupOptions: {
        input: imprint ? ["index.html", "imprint.html", "privacy.html"] : ["index.html"],
      },
    },
  };
});
