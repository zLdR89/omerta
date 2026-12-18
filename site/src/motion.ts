// Content-driven motion: every animation demonstrates real Omerta behaviour.
// No libraries. Everything respects prefers-reduced-motion and pauses off-screen.

const SVG_NS = 'http://www.w3.org/2000/svg';
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

const sleep = (ms: number) => new Promise<void>((resolve) => window.setTimeout(resolve, ms));

/** Resolves once `el` is on screen and the tab is visible. */
function visibilityGate(el: Element): { wait: () => Promise<void> } {
  let inView = false;
  let waiters: Array<() => void> = [];
  const flush = () => {
    if (inView && document.visibilityState === 'visible') {
      waiters.forEach((resolve) => resolve());
      waiters = [];
    }
  };
  new IntersectionObserver((entries) => {
    inView = entries.some((entry) => entry.isIntersecting);
    flush();
  }).observe(el);
  document.addEventListener('visibilitychange', flush);
  return {
    wait: () =>
      new Promise<void>((resolve) => {
        waiters.push(resolve);
        flush();
      }),
  };
}

/* ------------------------------------------------------------------ */
/* 1. Hero: live PII redaction of a synthetic bank record              */
/* ------------------------------------------------------------------ */

const SCRAMBLE = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_';

async function scramble(el: HTMLElement, from: string, to: string, duration: number): Promise<void> {
  const frames = Math.max(1, Math.round(duration / 40));
  for (let i = 1; i <= frames; i++) {
    const t = i / frames;
    const length = Math.round(from.length + (to.length - from.length) * t);
    const revealed = Math.floor(to.length * t);
    let text = to.slice(0, revealed);
    for (let c = revealed; c < length; c++) {
      text += SCRAMBLE[Math.floor(Math.random() * SCRAMBLE.length)];
    }
    el.textContent = text;
    await sleep(40);
  }
  el.textContent = to;
}

export function initRedactionDemo(): void {
  const card = document.querySelector<HTMLElement>('[data-redaction-demo]');
  if (!card) return;
  const fields = Array.from(card.querySelectorAll<HTMLElement>('[data-redact]')).map((el) => ({
    el,
    raw: el.textContent ?? '',
    safe: el.dataset.redact ?? '',
  }));

  const setState = (state: 'raw' | 'working' | 'safe') => {
    card.dataset.state = state;
  };
  const showRaw = () => {
    fields.forEach((field) => {
      field.el.textContent = field.raw;
      field.el.dataset.state = 'raw';
    });
    setState('raw');
  };
  const showSafe = () => {
    fields.forEach((field) => {
      field.el.textContent = field.safe;
      field.el.dataset.state = 'safe';
    });
    setState('safe');
  };

  if (reducedMotion.matches) {
    showSafe();
    return;
  }

  const gate = visibilityGate(card);
  const loop = async () => {
    for (;;) {
      await gate.wait();
      if (reducedMotion.matches) {
        showSafe();
        return;
      }
      showRaw();
      await sleep(1600);
      await gate.wait();
      setState('working');
      for (const field of fields) {
        field.el.dataset.state = 'working';
        await scramble(field.el, field.raw, field.safe, 520);
        field.el.dataset.state = 'safe';
        await sleep(140);
      }
      setState('safe');
      await sleep(3200);
    }
  };
  void loop();
}

/* ------------------------------------------------------------------ */
/* 2. Data-flow diagram: packets travel along the paths                */
/*    raw data in (brass dots) -> redacted / encrypted out (green)     */
/* ------------------------------------------------------------------ */

function packet(kind: 'in' | 'out', pathId: string, dur: number, begin: number): SVGElement {
  const shape =
    kind === 'in' ? document.createElementNS(SVG_NS, 'circle') : document.createElementNS(SVG_NS, 'rect');
  if (kind === 'in') {
    shape.setAttribute('r', '4');
  } else {
    shape.setAttribute('x', '-4');
    shape.setAttribute('y', '-4');
    shape.setAttribute('width', '8');
    shape.setAttribute('height', '8');
    shape.setAttribute('rx', '2');
  }
  shape.setAttribute('class', kind === 'in' ? 'packet packet-in' : 'packet packet-out');
  shape.setAttribute('opacity', '0');

  const motion = document.createElementNS(SVG_NS, 'animateMotion');
  motion.setAttribute('dur', `${dur}s`);
  motion.setAttribute('begin', `${-begin}s`);
  motion.setAttribute('repeatCount', 'indefinite');
  motion.setAttribute('calcMode', 'spline');
  motion.setAttribute('keyPoints', '0;1');
  motion.setAttribute('keyTimes', '0;1');
  motion.setAttribute('keySplines', '0.45 0 0.55 1');
  const mpath = document.createElementNS(SVG_NS, 'mpath');
  mpath.setAttribute('href', `#${pathId}`);
  motion.appendChild(mpath);

  const fade = document.createElementNS(SVG_NS, 'animate');
  fade.setAttribute('attributeName', 'opacity');
  fade.setAttribute('values', '0;1;1;0');
  fade.setAttribute('keyTimes', '0;0.12;0.85;1');
  fade.setAttribute('dur', `${dur}s`);
  fade.setAttribute('begin', `${-begin}s`);
  fade.setAttribute('repeatCount', 'indefinite');

  shape.append(motion, fade);
  return shape;
}

export function initFlowPackets(): void {
  if (reducedMotion.matches) return;
  document.querySelectorAll<SVGSVGElement>('svg[data-flow-diagram]').forEach((svg) => {
    const layer = document.createElementNS(SVG_NS, 'g');
    layer.setAttribute('aria-hidden', 'true');
    const DUR = 2.4;
    svg.querySelectorAll<SVGPathElement>('path[data-flow]').forEach((path, index) => {
      const kind = path.dataset.flow === 'out' ? 'out' : 'in';
      // Outbound packets leave half a cycle later, as if processed by the core.
      const phase = (index % 3) * 0.55 + (kind === 'out' ? DUR / 2 : 0);
      layer.append(packet(kind, path.id, DUR, DUR - phase), packet(kind, path.id, DUR, DUR - phase - DUR / 2));
    });
    svg.appendChild(layer);
    svg.classList.add('is-animated');

    new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) svg.unpauseAnimations();
      else svg.pauseAnimations();
    }).observe(svg);
  });
}

/* ------------------------------------------------------------------ */
/* 3. Integer count-up: shows exact int64 minor-unit math              */
/* ------------------------------------------------------------------ */

const moneyFormat = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

function formatCount(value: number, format: string | undefined): string {
  if (format === 'money') {
    // Integer minor units -> major units via string math, never floats.
    const negative = value < 0;
    const abs = Math.abs(value);
    const major = Math.floor(abs / 100);
    const minor = String(abs % 100).padStart(2, '0');
    const formatted = moneyFormat.format(major).replace(/\.00$/, '');
    return `${negative ? '-' : ''}${formatted}.${minor}`;
  }
  return String(value);
}

export function initCountUp(): void {
  const targets = document.querySelectorAll<HTMLElement>('[data-count-to]');
  if (!targets.length || reducedMotion.matches) return;

  const run = (el: HTMLElement) => {
    const target = Number.parseInt(el.dataset.countTo ?? '0', 10);
    const format = el.dataset.countFormat;
    const duration = 1400;
    const start = performance.now();
    el.dataset.counting = 'true';
    const frame = (now: number) => {
      const t = Math.min(1, (now - start) / duration);
      const eased = 1 - Math.pow(1 - t, 3);
      el.textContent = formatCount(Math.round(target * eased), format);
      if (t < 1) requestAnimationFrame(frame);
      else delete el.dataset.counting;
    };
    requestAnimationFrame(frame);
  };

  const observer = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        const el = entry.target as HTMLElement;
        if (entry.isIntersecting && !el.dataset.counting) run(el);
      });
    },
    { threshold: 0.6 },
  );
  targets.forEach((el) => observer.observe(el));
}

/* ------------------------------------------------------------------ */
/* 4. Hero headline decrypts once; section headings fade up            */
/* ------------------------------------------------------------------ */

// Narrow glyphs only, so the ciphertext stays close to the real line width.
const CIPHER = 'abcdefghijknopqrstuvxyz0123456789';

export function initHeadlineDecrypt(): void {
  if (reducedMotion.matches) return;
  const lines = Array.from(document.querySelectorAll<HTMLElement>('[data-decrypt]'));
  lines.forEach((line, lineIndex) => {
    const text = line.textContent ?? '';
    const overlay = document.createElement('span');
    overlay.className = 'decrypt-overlay';
    overlay.setAttribute('aria-hidden', 'true');
    line.append(overlay);
    line.classList.add('is-decrypting');

    // Each character locks at its own time: roughly left to right, with jitter.
    const start = 120 + lineIndex * 220;
    const span = 650;
    const lockAt = Array.from(text, (_, i) => start + (i / Math.max(1, text.length - 1)) * span * 0.7 + Math.random() * span * 0.3);
    const t0 = performance.now();

    const render = (now: number) => {
      const elapsed = now - t0;
      overlay.replaceChildren();
      let pending = false;
      let clear = '';
      const flush = () => {
        if (clear) overlay.append(clear);
        clear = '';
      };
      Array.from(text).forEach((char, i) => {
        if (char === ' ' || elapsed >= lockAt[i]) {
          clear += char;
          return;
        }
        pending = true;
        flush();
        const cipher = document.createElement('span');
        cipher.className = 'is-cipher';
        cipher.textContent = CIPHER[Math.floor(Math.random() * CIPHER.length)];
        overlay.append(cipher);
      });
      flush();
      if (pending) {
        window.setTimeout(() => requestAnimationFrame(render), 45);
      } else {
        overlay.remove();
        line.classList.remove('is-decrypting');
      }
    };
    requestAnimationFrame(render);
  });
}

export function initHeadingReveal(): void {
  if (reducedMotion.matches) return;
  const observer = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) return;
        entry.target.classList.add('is-revealed');
        observer.unobserve(entry.target);
      });
    },
    { threshold: 0.6 },
  );
  document.querySelectorAll<HTMLElement>('main h2').forEach((heading) => {
    heading.classList.add('heading-reveal');
    observer.observe(heading);
  });
}

/* ------------------------------------------------------------------ */
/* 5. Journey: one transaction morphs through four guarantees          */
/* ------------------------------------------------------------------ */

type Tone = 'raw' | 'sealed' | 'exact' | 'safe' | 'dim' | 'neutral';
interface JourneyStep {
  header: string;
  badge: string;
  footer: string;
  rows: Array<[label: string, value: string, tone: Tone]>;
}

const CIPHERTEXT = 'v1:q8Zk3Jp9QxN2vR7wLcT0=';

const JOURNEY: JourneyStep[] = [
  {
    header: 'GET /accounts/{id}/transactions',
    badge: 'AIS · read-only',
    footer: 'scope: accounts · balances · transactions · no payments',
    rows: [
      ['counterparty', 'Jonas Becker', 'raw'],
      ['iban', 'DE89370400440532013000', 'raw'],
      ['remittance', 'jonas.becker@example.com', 'raw'],
      ['amount', '"-1250.00"', 'neutral'],
    ],
  },
  {
    header: 'INSERT INTO transactions',
    badge: 'AES-256-GCM',
    footer: 'AAD workspace:<id>:account:<id> · fresh 96-bit nonce',
    rows: [
      ['counterparty', 'Jonas Becker', 'neutral'],
      ['iban_masked', 'DE89 **** **** **** 3000', 'sealed'],
      ['raw_payload', CIPHERTEXT, 'sealed'],
      ['amount', '"-1250.00"', 'neutral'],
    ],
  },
  {
    header: 'ledger',
    badge: 'int64 · ISO-4217',
    footer: '-1250.00 EUR = -125000 minor units · zero float drift',
    rows: [
      ['counterparty', 'Jonas Becker', 'dim'],
      ['iban_masked', 'DE89 **** **** **** 3000', 'dim'],
      ['raw_payload', CIPHERTEXT, 'dim'],
      ['amount_minor', '-125000', 'exact'],
    ],
  },
  {
    header: 'MCP payload · strict',
    badge: 'LLM-safe',
    footer: 'deterministic pseudonyms · amounts stay exact',
    rows: [
      ['counterparty_label', 'PERSON_5E959545', 'safe'],
      ['iban', '[REDACTED_IBAN]', 'safe'],
      ['remittance', '[REDACTED_EMAIL]', 'safe'],
      ['amount_minor', '-125000', 'neutral'],
    ],
  },
];

const morphTokens = new WeakMap<Element, number>();

async function morph(el: HTMLElement, to: string, duration: number): Promise<void> {
  const from = el.textContent ?? '';
  if (from === to) return;
  const token = (morphTokens.get(el) ?? 0) + 1;
  morphTokens.set(el, token);
  if (reducedMotion.matches) {
    el.textContent = to;
    return;
  }
  const frames = Math.max(1, Math.round(duration / 35));
  for (let i = 1; i <= frames; i++) {
    await sleep(35);
    if (morphTokens.get(el) !== token) return;
    const t = i / frames;
    const length = Math.round(from.length + (to.length - from.length) * t);
    const revealed = Math.floor(to.length * t);
    let text = to.slice(0, revealed);
    for (let c = revealed; c < length; c++) {
      const keep = to[c] === ' ' || to[c] === '*';
      text += keep ? to[c] : SCRAMBLE[Math.floor(Math.random() * SCRAMBLE.length)];
    }
    el.textContent = text;
  }
  el.textContent = to;
}

export function initJourney(): void {
  const section = document.querySelector<HTMLElement>('[data-journey]');
  const track = section?.querySelector<HTMLElement>('.journey-track');
  if (!section || !track) return;

  const part = (name: string) => section.querySelector<HTMLElement>(`[data-j="${name}"]`);
  const header = part('header');
  const badge = part('badge');
  const footer = part('footer');
  const labels = Array.from(section.querySelectorAll<HTMLElement>('[data-part="label"]'));
  const values = Array.from(section.querySelectorAll<HTMLElement>('[data-part="value"]'));
  const steps = Array.from(section.querySelectorAll<HTMLElement>('.journey-step'));

  let current = 0;
  const show = (index: number) => {
    const step = JOURNEY[index];
    section.dataset.step = String(index);
    steps.forEach((li, i) => li.toggleAttribute('data-active', i === index));
    if (header) void morph(header, step.header, 380);
    if (badge) badge.textContent = step.badge;
    if (footer) void morph(footer, step.footer, 420);
    step.rows.forEach(([label, value, tone], i) => {
      if (labels[i]) void morph(labels[i], label, 320);
      if (values[i]) {
        values[i].dataset.tone = tone;
        void morph(values[i], value, 480 + i * 90);
      }
    });
  };

  let queued = false;
  const update = () => {
    queued = false;
    const rect = track.getBoundingClientRect();
    const total = rect.height - window.innerHeight;
    if (total <= 0) return;
    const p = Math.min(1, Math.max(0, -rect.top / total));
    const raw = p * JOURNEY.length;
    const index = Math.min(JOURNEY.length - 1, Math.floor(raw));
    const f = Math.min(1, raw - index);
    section.style.setProperty('--p', p.toFixed(4));
    section.style.setProperty('--g', Math.min(JOURNEY.length - 1, Math.max(0, raw - 0.5)).toFixed(4));
    if (!reducedMotion.matches) {
      // Flat and readable mid-step, tilting as it hands over to the next state.
      const swing = 1 - Math.sin(f * Math.PI);
      section.style.setProperty('--ry', `${((f - 0.5) * -22 * swing).toFixed(2)}deg`);
      section.style.setProperty('--rx', `${((f - 0.5) * 8 * swing).toFixed(2)}deg`);
      section.style.setProperty('--sc', (1 - 0.06 * swing).toFixed(4));
    }
    if (index !== current) {
      current = index;
      show(index);
    }
  };
  const schedule = () => {
    if (!queued) {
      queued = true;
      requestAnimationFrame(update);
    }
  };
  window.addEventListener('scroll', schedule, { passive: true });
  window.addEventListener('resize', schedule);
  update();
}
