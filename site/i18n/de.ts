/**
 * German copy for the landing page (`/de/`), applied at build time to the rendered English page.
 *
 * Each entry is [English source fragment, German replacement]. Whitespace runs match flexibly; everything
 * else must match exactly (HTML entities included). Every English fragment must occur at least once,
 * otherwise the build fails, so English copy edits cannot silently leave stale German text behind.
 * Short fragments carry their surrounding markup (`>Text<`) to avoid matching inside attributes or URLs.
 * Order matters: longer, more specific fragments come first.
 */
export const DE_TRANSLATIONS: ReadonlyArray<readonly [string, string]> = [
  // ---------------------------------------------------------------- <head>
  [
    '<title>Omerta — Local-First, Read-Only Open Banking &amp; AI-Safe Personal Finance</title>',
    '<title>Omerta — Local-First Open Banking, strikt read-only &amp; KI-sichere Finanzverwaltung</title>',
  ],
  [
    'content="Omerta is a self-hosted, privacy-first Open Banking hub: strictly read-only bank sync (AIS), AES-256-GCM encryption, exact int64 money math, and an AI-safe MCP server with PII redaction. One static Go binary. AGPL-3.0."',
    'content="Omerta ist ein selbst gehosteter Open-Banking-Hub mit Fokus auf Datenschutz: strikt lesender Bank-Sync (AIS), AES-256-GCM-Verschlüsselung, centgenaue int64-Beträge und ein KI-sicherer MCP-Server mit PII-Schwärzung. Ein statisches Go-Binary. AGPL-3.0."',
  ],
  [
    'content="Omerta — What happens in your homelab stays in your homelab."',
    'content="Omerta — Was in deinem Homelab passiert, bleibt in deinem Homelab."',
  ],
  [
    'content="Self-hosted, read-only Open Banking hub and AI-safe personal finance engine. Local-first, encrypted, zero lock-in."',
    'content="Selbst gehosteter, strikt lesender Open-Banking-Hub und KI-sichere Finanzverwaltung. Local-first, verschlüsselt, ohne Lock-in."',
  ],
  [
    'content="Omerta dashboard with multi-currency net worth, built from synthetic demo data"',
    'content="Omerta-Dashboard mit Gesamtvermögen in mehreren Währungen, erstellt aus synthetischen Demodaten"',
  ],
  [
    'content="Read-only bank sync, AES-256-GCM, int64 money math, AI-safe MCP with PII redaction."',
    'content="Lesender Bank-Sync, AES-256-GCM, centgenaue int64-Beträge, KI-sicherer MCP mit PII-Schwärzung."',
  ],

  // ---------------------------------------------------------------- Header
  ['>Skip to content</a>', '>Zum Inhalt springen</a>'],
  ['<span class="sr-only"> — back to top</span>', '<span class="sr-only"> — nach oben</span>'],
  ['aria-label="Primary"', 'aria-label="Hauptnavigation"'],
  ['href="#features">Features</a>', 'href="#features">Funktionen</a>'],
  ['href="#security">Security</a>', 'href="#security">Sicherheit</a>'],
  ['href="#quickstart">Quickstart</a>', 'href="#quickstart">Schnellstart</a>'],
  ['href="#support">Support</a>', 'href="#support">Unterstützen</a>'],
  ['aria-label="Menu"', 'aria-label="Menü"'],
  ['>Switch to light theme</span>', '>Zum hellen Design wechseln</span>'],
  ['>Switch to dark theme</span>', '>Zum dunklen Design wechseln</span>'],
  ['aria-label="Switch to light theme"', 'aria-label="Zum hellen Design wechseln"'],
  ['title="Toggle dark / light theme"', 'title="Dunkles / helles Design umschalten"'],
  [
    'aria-label="Omerta source code on GitHub (opens in a new tab)"',
    'aria-label="Omerta-Quellcode auf GitHub (öffnet in neuem Tab)"',
  ],
  ['title="View on GitHub"', 'title="Auf GitHub ansehen"'],
  ['<span class="hidden sm:inline lg:hidden xl:inline">Launch Live Demo</span>', '<span class="hidden sm:inline lg:hidden xl:inline">Live-Demo starten</span>'],

  // ---------------------------------------------------------------- Hero
  [
    'v0.5.0 — Shared workspaces, combined view &amp; your own AI provider',
    'v0.5.0 — Gemeinsame Workspaces, Gesamtansicht &amp; eigener KI-Anbieter',
  ],
  ['data-decrypt>Your bank data.</span>', 'data-decrypt>Deine Bankdaten.</span>'],
  ['data-decrypt>Your hardware.</span>', 'data-decrypt>Deine Hardware.</span>'],
  ['data-decrypt>Your rules.</span>', 'data-decrypt>Deine Regeln.</span>'],
  [
    'Omerta is a self-hosted, local-first Open Banking hub. It syncs your accounts',
    'Omerta ist ein selbst gehosteter Local-First-Open-Banking-Hub. Er synchronisiert deine Konten',
  ],
  ['>strictly read-only</strong>, keeps every secret encrypted at rest,', '>strikt lesend</strong>, speichert jedes Secret verschlüsselt'],
  ['and lets AI assistants query your finances through a', 'und lässt KI-Assistenten deine Finanzen über einen'],
  [
    '>PII-redacting MCP server</strong> — all from a single static Go binary.',
    '>MCP-Server mit PII-Schwärzung</strong> abfragen — alles aus einem einzigen statischen Go-Binary.',
  ],
  ['</svg> Launch Live Demo', '</svg> Live-Demo starten'],
  ['</svg> Self-Host in 60s', '</svg> In 60 s selbst hosten'],
  ['</svg> View on GitHub', '</svg> Auf GitHub ansehen'],
  ['</svg> No tracking, no cookies</li>', '</svg> Kein Tracking, keine Cookies</li>'],
  ['</svg> SQLite or PostgreSQL</li>', '</svg> SQLite oder PostgreSQL</li>'],
  [
    'alt="Omerta dashboard: net liquidity, free-to-spend forecast, upcoming contracts and budgets (synthetic demo data)"',
    'alt="Omerta-Dashboard: Nettoliquidität, Prognose des frei verfügbaren Betrags, anstehende Verträge und Budgets (synthetische Demodaten)"',
  ],
  [
    'Omerta dashboard captured from the deterministic --clean-ui demo.',
    'Omerta-Dashboard, aufgenommen in der deterministischen --clean-ui-Demo.',
  ],
  [
    'alt="Omerta mobile app in dark mode (synthetic demo data)"',
    'alt="Omerta Mobile-App im dunklen Design (synthetische Demodaten)"',
  ],
  ['<span class="badge-raw">Contains PII</span>', '<span class="badge-raw">Enthält PII</span>'],
  ['<span class="badge-working">Redacting</span>', '<span class="badge-working">Schwärze …</span>'],
  [
    "Omerta's strict redaction mode replaces the counterparty name with the deterministic pseudonym PERSON_5E959545 and the IBAN and e-mail address with [REDACTED_IBAN] and [REDACTED_EMAIL] before any data reaches an AI model. The amount stays exact.",
    'Omertas strikter Schwärzungsmodus ersetzt den Namen der Gegenpartei durch das deterministische Pseudonym PERSON_5E959545 sowie IBAN und E-Mail-Adresse durch [REDACTED_IBAN] und [REDACTED_EMAIL], bevor Daten ein KI-Modell erreichen. Der Betrag bleibt exakt.',
  ],

  // ---------------------------------------------------------------- Journey
  ['>Life of one transaction</p>', '>Der Weg einer Buchung</p>'],
  ['>Trust is the feature.</h2>', '>Vertrauen ist das Feature.</h2>'],
  [
    'Follow a single rent payment through Omerta. Every guarantee below is enforced in code, covered by regression tests and checked in CI.',
    'Verfolge eine einzelne Mietzahlung durch Omerta. Jede Zusicherung unten ist im Code erzwungen, durch Regressionstests abgedeckt und wird in der CI geprüft.',
  ],
  ['>Read-only in</h3>', '>Rein: nur lesend</h3>'],
  [
    'PSD2 AIS and FinTS fetch account information only. There is no payment-initiation code path, and FinTS PINs and TANs live in memory for a single session.',
    'PSD2 AIS und FinTS rufen ausschließlich Kontoinformationen ab. Es gibt keinen Code-Pfad für Zahlungsauslösung, und FinTS-PINs und -TANs leben nur für eine Sitzung im Arbeitsspeicher.',
  ],
  ['>Sealed at rest</h3>', '>Verschlüsselt gespeichert</h3>'],
  [
    'The raw bank payload is encrypted with AES-256-GCM and bound to its workspace and account via AAD. IBANs are stored masked; connector tokens and keys are sealed the same way.',
    'Die Rohdaten der Bank werden mit AES-256-GCM verschlüsselt und per AAD an Workspace und Konto gebunden. IBANs werden maskiert gespeichert, Connector-Tokens und Schlüssel genauso verschlüsselt.',
  ],
  ['>Exact to the cent</h3>', '>Centgenau</h3>'],
  [
    '</code> minor units with ISO-4217 codes. No float ever touches a balance, so sums and FX conversions are reproducible.',
    '</code>-Cent-Beträgen mit ISO-4217-Codes. Kein Float berührt je einen Kontostand, darum sind Summen und Währungsumrechnungen reproduzierbar.',
  ],
  ['Amounts become <code', 'Beträge werden zu <code'],
  ['>Redacted out</h3>', '>Raus: geschwärzt</h3>'],
  [
    'Before an AI assistant sees anything, names become stable pseudonyms and IBANs and e-mails are removed. Digests carry no counterparties, and MCP tokens can never reach secrets.',
    'Bevor ein KI-Assistent etwas sieht, werden Namen zu stabilen Pseudonymen und IBANs sowie E-Mails entfernt. Zusammenfassungen enthalten keine Gegenparteien, und MCP-Tokens kommen nie an Secrets.',
  ],
  ['>Zero lock-in.</strong>', '>Kein Lock-in.</strong>'],
  [
    'One-click CSV export, secret-free JSON workspace backups and idempotent restore. Your data leaves whenever you do.',
    'CSV-Export mit einem Klick, JSON-Backups ohne Secrets und idempotente Wiederherstellung. Deine Daten gehen, wann immer du gehst.',
  ],

  // ---------------------------------------------------------------- Feature tour
  ['>Feature tour</p>', '>Funktionen im Überblick</p>'],
  ["Everything your bank app won't do for you.", 'Alles, was deine Banking-App nicht für dich tut.'],
  ['Real screenshots from the deterministic <code', 'Echte Screenshots aus der deterministischen <code'],
  ['</code> demo. Synthetic data only — no real accounts were harmed.', '</code>-Demo. Nur synthetische Daten — kein echtes Konto kam zu Schaden.'],
  ['aria-label="Feature showcase"', 'aria-label="Funktionen"'],
  ['>Bank Sync &amp; CSV Merge</span>', '>Bank-Sync &amp; CSV-Zusammenführung</span>'],
  ['>PSD2, FinTS &amp; historical imports</span>', '>PSD2, FinTS &amp; historische Importe</span>'],
  ['>Multi-Workspace &amp; FX</span>', '>Mehrere Workspaces &amp; Währungen</span>'],
  ['>ECB-consolidated net worth</span>', '>Gesamtvermögen in EZB-Kursen</span>'],
  ['>Contracts, Forecast &amp; Budgets</span>', '>Verträge, Prognose &amp; Budgets</span>'],
  ['>Price-hike radar, 90-day cashflow</span>', '>Preiserhöhungs-Radar, 90-Tage-Cashflow</span>'],
  ['>Alerts &amp; Digests</span>', '>Alarme &amp; Zusammenfassungen</span>'],
  ['>Webhooks + weekly/monthly summaries</span>', '>Webhooks + wöchentliche/monatliche Übersichten</span>'],
  ['>AI / MCP Privacy Layer</span>', '>KI-/MCP-Datenschutzschicht</span>'],
  ['>Raw record vs. redacted payload</span>', '>Rohdatensatz vs. geschwärzte Daten</span>'],

  // Panel: Bank sync
  [
    'alt="Transactions view with smart search, categories and per-person attribution (dark, synthetic data)"',
    'alt="Umsatzansicht mit Suche, Kategorien und Zuordnung pro Person (dunkel, synthetische Daten)"',
  ],
  [
    'alt="Transactions view with smart search, categories and per-person attribution (light, synthetic data)"',
    'alt="Umsatzansicht mit Suche, Kategorien und Zuordnung pro Person (hell, synthetische Daten)"',
  ],
  ['>Every account. One read-only hub.</h3>', '>Alle Konten. Ein lesender Hub.</h3>'],
  [
    'with an in-app key &amp; certificate wizard and consent-expiry warnings.',
    'mit Assistent für Schlüssel &amp; Zertifikat direkt in der App und Warnung vor ablaufender Zustimmung.',
  ],
  ['with pushTAN — PINs are never stored.', 'mit pushTAN — PINs werden nie gespeichert.'],
  ['>Finanzguru, bank &amp; brokerage CSV</strong>', '>Finanzguru-, Bank- &amp; Depot-CSV</strong>'],
  [
    'imports with automatic IBAN-hash account merge and overlap dedup.',
    'importieren, mit automatischer Kontozusammenführung per IBAN-Hash und Duplikaterkennung.',
  ],

  // Panel: Multi-workspace & FX
  [
    'alt="Nordic Studio UG business workspace with EUR and USD accounts consolidated via ECB FX rates (dark, synthetic data)"',
    'alt="Business-Workspace Nordic Studio UG mit EUR- und USD-Konten, zusammengefasst über EZB-Kurse (dunkel, synthetische Daten)"',
  ],
  [
    'alt="Nordic Studio UG business workspace with EUR and USD accounts consolidated via ECB FX rates (light, synthetic data)"',
    'alt="Business-Workspace Nordic Studio UG mit EUR- und USD-Konten, zusammengefasst über EZB-Kurse (hell, synthetische Daten)"',
  ],
  ['>Personal, household &amp; business — separated.</h3>', '>Privat, Haushalt &amp; Business — sauber getrennt.</h3>'],
  ['<span>Isolated <strong', '<span>Getrennte <strong'],
  ['>personal, household and business</strong> workspaces with per-person attribution.', '>Workspaces für Privat, Haushalt und Business</strong> mit Zuordnung pro Person.'],
  ['>ECB daily reference rates</strong>', '>Tägliche EZB-Referenzkurse</strong>'],
  [
    'consolidate EUR + USD balances into one net worth — integer math end to end.',
    'fassen EUR- und USD-Salden zu einem Gesamtvermögen zusammen — durchgehend mit Ganzzahlen gerechnet.',
  ],
  ['Cash + depot holdings (integer micro-shares) in a single view.', 'Konten + Depotbestände (ganzzahlige Mikro-Anteile) in einer Ansicht.'],
  [
    'EUR · int64 minor units, half-up rounding, no float ever touches the value',
    'EUR · int64-Cent-Beträge, kaufmännisch gerundet, kein Float berührt den Wert',
  ],

  // Panel: Contracts
  [
    'alt="Contracts view with recurring obligations, price-increase alerts and cancellation deadlines (dark, synthetic data)"',
    'alt="Vertragsansicht mit wiederkehrenden Zahlungen, Preiserhöhungs-Alarmen und Kündigungsfristen (dunkel, synthetische Daten)"',
  ],
  [
    'alt="Contracts view with recurring obligations, price-increase alerts and cancellation deadlines (light, synthetic data)"',
    'alt="Vertragsansicht mit wiederkehrenden Zahlungen, Preiserhöhungs-Alarmen und Kündigungsfristen (hell, synthetische Daten)"',
  ],
  ["Know what's coming before it lands.", 'Wissen, was kommt, bevor es abgebucht wird.'],
  ['>Recurring-bill detection</strong>', '>Erkennung wiederkehrender Zahlungen</strong>'],
  ['with price-increase radar and cancellation-deadline reminders.', 'mit Preiserhöhungs-Radar und Erinnerung an Kündigungsfristen.'],
  ['>Category budgets</strong> with exact <code', '>Kategorie-Budgets</strong> mit exakten Zuständen <code'],
  ['</code> states.', '</code>.'],
  ['>Free-to-spend forecast</strong> across 30 / 60 / 90 days.', '>Prognose des frei verfügbaren Betrags</strong> über 30 / 60 / 90 Tage.'],

  // Panel: Alerts
  [
    'alt="Notification channels and a PII-free weekly digest preview (dark, synthetic data)"',
    'alt="Benachrichtigungskanäle und Vorschau einer PII-freien Wochenübersicht (dunkel, synthetische Daten)"',
  ],
  [
    'alt="Notification channels and a PII-free weekly digest preview (light, synthetic data)"',
    'alt="Benachrichtigungskanäle und Vorschau einer PII-freien Wochenübersicht (hell, synthetische Daten)"',
  ],
  ['>Proactive, not noisy.</h3>', '>Proaktiv, nicht nervig.</h3>'],
  ['<span>Encrypted webhook presets for <strong', '<span>Verschlüsselte Webhook-Vorlagen für <strong'],
  ['>Home Assistant, ntfy, Matrix</strong> and custom JSON.', '>Home Assistant, ntfy, Matrix</strong> und eigenes JSON.'],
  [
    'Deduplicated alerts for consent expiry, price hikes, deadlines and budget breaches.',
    'Alarme ohne Dopplungen bei ablaufender Zustimmung, Preiserhöhungen, Fristen und Budgetüberschreitungen.',
  ],
  ['>PII-free weekly &amp; monthly digests</strong>', '>PII-freie Wochen- &amp; Monatsübersichten</strong>'],
  ['— cashflow, budgets and fixed costs, no counterparties.', '— Cashflow, Budgets und Fixkosten, ohne Gegenparteien.'],

  // Panel: AI / MCP
  [
    'alt="AI and MCP settings with scoped read-only tokens and redaction mode selector (dark, synthetic data)"',
    'alt="KI- und MCP-Einstellungen mit lesenden Tokens pro Bereich und Auswahl des Schwärzungsmodus (dunkel, synthetische Daten)"',
  ],
  [
    'alt="AI and MCP settings with scoped read-only tokens and redaction mode selector (light, synthetic data)"',
    'alt="KI- und MCP-Einstellungen mit lesenden Tokens pro Bereich und Auswahl des Schwärzungsmodus (hell, synthetische Daten)"',
  ],
  ['>Raw bank record</span>', '>Roher Bankdatensatz</span>'],
  ['text-critical-ink">Contains PII</span>', 'text-critical-ink">Enthält PII</span>'],
  ['>Ask AI. Leak nothing.</h3>', '>KI fragen. Nichts preisgeben.</h3>'],
  ['<span>9 read-only MCP tools via <code', '<span>9 lesende MCP-Tools über <code'],
  ['</code> or <code', '</code> oder <code'],
  ['<span>Redaction modes: <strong', '<span>Schwärzungsmodi: <strong'],
  ['(default for cloud), balanced, full (local only).', '(Standard für Cloud), balanced, full (nur lokal).'],
  ['Tokens can never reach connector secrets or admin routes.', 'Tokens kommen nie an Connector-Secrets oder Admin-Routen.'],
  [
    "Actual output of Omerta's redactor for a synthetic record. Pseudonyms are deterministic, so recurring payments still cluster — without the model ever learning a name.",
    'Echte Ausgabe von Omertas Schwärzung für einen synthetischen Datensatz. Pseudonyme sind deterministisch, wiederkehrende Zahlungen bleiben also gruppierbar — ohne dass das Modell je einen Namen erfährt.',
  ],

  // ---------------------------------------------------------------- Security & architecture
  ['>Security &amp; architecture</p>', '>Sicherheit &amp; Architektur</p>'],
  ['>One binary. Data flows one way.</h2>', '>Ein Binary. Daten fließen in eine Richtung.</h2>'],
  [
    'Banks and files flow into a single local process. Everything that leaves it is read-only, redacted or encrypted — and nothing phones home.',
    'Banken und Dateien fließen in einen einzigen lokalen Prozess. Alles, was ihn verlässt, ist lesend, geschwärzt oder verschlüsselt — und nichts telefoniert nach Hause.',
  ],
  [
    'Omerta data flow: banks, FinTS and CSV imports flow read-only into the local binary, which serves the Web PWA, a redacted MCP server and encrypted webhooks.',
    'Omerta-Datenfluss: Banken, FinTS und CSV-Importe fließen nur lesend in das lokale Binary, das die Web-PWA, einen geschwärzten MCP-Server und verschlüsselte Webhooks bereitstellt.',
  ],
  ['>Omerta data-flow diagram</title>', '>Omerta-Datenflussdiagramm</title>'],
  [
    'Banks via PSD2 and FinTS plus CSV imports flow read-only into the local Omerta binary, which stores AES-256-GCM encrypted secrets in SQLite or PostgreSQL and serves the Web PWA, a PII-redacted read-only MCP server, and encrypted webhooks.',
    'Banken über PSD2 und FinTS sowie CSV-Importe fließen nur lesend in das lokale Omerta-Binary. Es speichert mit AES-256-GCM verschlüsselte Secrets in SQLite oder PostgreSQL und stellt die Web-PWA, einen lesenden MCP-Server mit PII-Schwärzung und verschlüsselte Webhooks bereit.',
  ],
  ['>read-only</text>', '>nur lesend</text>'],
  ['>Banks (PSD2 AIS)</text>', '>Banken (PSD2 AIS)</text>'],
  ['>CSV / XLSX import</text>', '>CSV-/XLSX-Import</text>'],
  ['>IBAN-hash merge</text>', '>IBAN-Hash-Abgleich</text>'],
  ['>IBAN merge</text>', '>IBAN-Abgleich</text>'],
  ['>Omerta binary</text>', '>Omerta-Binary</text>'],
  ['>single static Go · non-root</text>', '>statisches Go · ohne Root</text>'],
  ['>AES-256-GCM secrets</text>', '>AES-256-GCM-Secrets</text>'],
  ['>int64 minor units</text>', '>int64-Cent-Beträge</text>'],
  ['>Read-only MCP</text>', '>Lesender MCP</text>'],
  ['>PII redaction: strict</text>', '>PII-Schwärzung: strict</text>'],
  ['>Webhooks &amp; digests</text>', '>Webhooks &amp; Übersichten</text>'],
  ['>encrypted · PII-free</text>', '>verschlüsselt · PII-frei</text>'],
  ['>encrypted</text>', '>verschlüsselt</text>'],
  ['>Raw bank data, read-only in</span>', '>Rohe Bankdaten, nur lesend hinein</span>'],
  ['>Redacted or encrypted out</span>', '>Geschwärzt oder verschlüsselt hinaus</span>'],
  ['>CI security gates</span>', '>Sicherheitsprüfungen in der CI</span>'],
  ['</svg>non-root distroless</span>', '</svg>Distroless, ohne Root</span>'],
  ['</svg> Security policy &amp; guardrails', '</svg> Sicherheitsrichtlinie &amp; Leitplanken (EN)'],
  ['</svg> OpenAPI 3.1 specification', '</svg> OpenAPI-3.1-Spezifikation'],

  // ---------------------------------------------------------------- Quickstart
  ['>60-second quickstart</p>', '>Schnellstart in 60 Sekunden</p>'],
  ['>Pick your runtime. Paste. Done.</h2>', '>Umgebung wählen. Einfügen. Fertig.</h2>'],
  ['Binds to <code', 'Lauscht standardmäßig nur auf <code'],
  [
    '</code> by default. Put it behind your own reverse proxy when you are ready.',
    '</code>. Hänge es hinter deinen eigenen Reverse-Proxy, sobald du so weit bist.',
  ],
  ['</svg> Instant local demo', '</svg> Lokale Demo'],
  ['aria-label="Quickstart method"', 'aria-label="Installationsart"'],
  ['<span>Zero-config SQLite by default · PostgreSQL via <code', '<span>Standardmäßig SQLite ohne Konfiguration · PostgreSQL über <code'],
  ['</svg> Static binary / Proxmox LXC', '</svg> Statisches Binary / Proxmox LXC'],
  ['aria-label="Copy local demo commands"', 'aria-label="Befehle für die lokale Demo kopieren"'],
  ['aria-label="Copy Docker commands"', 'aria-label="Docker-Befehle kopieren"'],
  ['aria-label="Copy static binary commands"', 'aria-label="Befehle für das statische Binary kopieren"'],
  ['<span class="copy-label">Copy</span>', '<span class="copy-label">Kopieren</span>'],
  [
    '# Isolated, sandboxed demo with synthetic data (no outbound calls)',
    '# Isolierte Sandbox-Demo mit synthetischen Daten (keine ausgehenden Verbindungen)',
  ],
  [
    '# Generate the master key once and back up omerta.env — it encrypts every secret at rest',
    '# Master-Key einmal erzeugen und omerta.env sichern — er verschlüsselt alle gespeicherten Secrets',
  ],
  ['# Linux amd64 (use omerta-linux-arm64 on ARM)', '# Linux amd64 (auf ARM omerta-linux-arm64 verwenden)'],
  ['# Open http://127.0.0.1:8081 and click "Launch Live Demo"', '# Öffne http://127.0.0.1:8081 und klicke auf „Launch Live Demo“'],
  ['# Open http://127.0.0.1:8080', '# Öffne http://127.0.0.1:8080'],
  ['# Proxmox VE: see the LXC helper script in the quickstart docs', '# Proxmox VE: siehe LXC-Helper-Script in der Schnellstart-Doku (EN)'],
  ['Full quickstart guide <', 'Vollständige Anleitung (EN) <'],

  // ---------------------------------------------------------------- Roadmap
  ['>Transparent roadmap</p>', '>Offene Roadmap</p>'],
  ['>Where Omerta is heading.</h2>', '>Wohin Omerta sich entwickelt.</h2>'],
  ['</svg> Shipped', '</svg> Erschienen'],
  ['>Now · <span', '>Jetzt · <span'],
  [
    'Open source on GitHub with multi-arch GHCR images and checksummed binaries. Multi-bank hub, Web PWA, shared workspaces, combined view, AI provider of your choice, read-only MCP with PII redaction, backup &amp; restore.',
    'Open Source auf GitHub mit Multi-Arch-Images auf GHCR und Binaries mit Prüfsummen. Hub für mehrere Banken, Web-PWA, gemeinsame Workspaces, Gesamtansicht, KI-Anbieter nach Wahl, lesender MCP mit PII-Schwärzung, Backup &amp; Wiederherstellung.',
  ],
  ['</svg> Next', '</svg> Als Nächstes'],
  ['>Public demo &amp; community</h3>', '>Öffentliche Demo &amp; Community</h3>'],
  [
    'A public sandboxed demo, Proxmox helper-script listing and community CSV / connector templates shaped by early feedback.',
    'Eine öffentliche Sandbox-Demo, Aufnahme in die Proxmox Helper-Scripts und CSV-/Connector-Vorlagen aus der Community, geformt durch erstes Feedback.',
  ],
  ['</svg> Planned', '</svg> Geplant'],
  ['>Phase 4 · Native mobile</h3>', '>Phase 4 · Native Mobile-App</h3>'],
  [
    'Native iOS &amp; Android app built against the stabilized v1 API — same privacy model, in your pocket.',
    'Native App für iOS &amp; Android auf Basis der stabilisierten v1-API — gleiches Datenschutzmodell, in deiner Tasche.',
  ],

  // ---------------------------------------------------------------- Interactive Mobile Demo
  ['aria-label="Try the interactive mobile app demo below"', 'aria-label="Interaktive Mobile-App-Demo unten ausprobieren"'],
  ['Interactive demo', 'Interaktive Demo'],
  ['>Interactive mobile app</p>', '>Interaktive Mobile-App</p>'],
  ['Try Omerta right in your browser.', 'Probiere Omerta direkt im Browser aus.'],
  [
    'The phone on the right runs the real Flutter app directly in this tab on deterministic synthetic data — zero server calls, zero cookies, isolated to your browser.',
    'Das Smartphone rechts führt die echte Flutter-App direkt in diesem Tab mit deterministischen synthetischen Daten aus — ohne Server-Aufrufe, ohne Cookies, isoliert in deinem Browser.',
  ],
  [
    'Switch workspaces and person filters from the global top bar on every tab.',
    'Wechsle Workspaces und Personenfilter über die globale Kopfleiste auf jedem Tab.',
  ],
  [
    'Open <strong class="font-semibold text-foreground">Transactions</strong> to inspect unread Vault Brass dots, pending bookings, and planned forecasts.',
    'Öffne <strong class="font-semibold text-foreground">Umsätze</strong> für neue Buchungspunkte in Vault Brass, vorgemerkte Umsätze und geplante Prognosen.',
  ],
  [
    'Swipe rows to categorize or mark transfers, explore analytics, and customize dashboard cards.',
    'Wische Einträge zum Kategorisieren oder als Umbuchung, prüfe die Auswertung und passe die Übersicht an.',
  ],
  [
    'Toggle Dark / Light mode in the header above — the embedded app follows live.',
    'Wechsle oben zwischen Dark- und Light-Mode — die eingebettete App folgt sofort live.',
  ],
  ['Reset demo data', 'Demodaten zurücksetzen'],
  ['data-demo-title="Interactive Omerta mobile app demo"', 'data-demo-title="Interaktive Omerta Mobile-App-Demo"'],
  [
    'alt="Preview of the interactive Omerta mobile app (synthetic demo data)"',
    'alt="Vorschau der interaktiven Omerta Mobile-App (synthetische Demodaten)"',
  ],
  ['Loading interactive app…', 'Interaktive App wird geladen …'],

  // ---------------------------------------------------------------- Support
  ['>Support Omerta</p>', '>Omerta unterstützen</p>'],
  ['An offer you can refuse.', 'Ein Angebot, das du ablehnen kannst.'],
  [
    'Omerta is free software, built in spare time. If it saves you money or nerves, you can support its development.',
    'Omerta ist freie Software und entsteht in der Freizeit. Wenn es dir Geld oder Nerven spart, kannst du die Entwicklung unterstützen.',
  ],
  [
    'Voluntary, no perks, no obligations. A star or a bug report helps just as much.',
    'Freiwillig, ohne Gegenleistung, ohne Verpflichtung. Ein Stern oder ein Fehlerbericht hilft genauso.',
  ],
  ['Buy me a coffee on Ko-fi', 'Kaffee ausgeben auf Ko-fi'],
  ['Sponsor on GitHub', 'Auf GitHub sponsern'],

  // ---------------------------------------------------------------- Footer
  ['Free software under the', 'Freie Software unter der'],
  [
    'This site sets no cookies and loads nothing from third parties.',
    'Diese Seite setzt keine Cookies und lädt nichts von Drittanbietern.',
  ],
  ['aria-label="Footer"', 'aria-label="Fußzeile"'],
  ['rel="noopener noreferrer">Quickstart</a>', 'rel="noopener noreferrer">Schnellstart (EN)</a>'],
  ['rel="noopener noreferrer">Security Policy</a>', 'rel="noopener noreferrer">Sicherheitsrichtlinie (EN)</a>'],
];
