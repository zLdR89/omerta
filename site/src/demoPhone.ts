import type { Theme } from './theme';

let activeFrame: HTMLIFrameElement | null = null;

function currentTheme(): Theme {
  return document.documentElement.classList.contains('dark') ? 'dark' : 'light';
}

function currentLang(): 'de' | 'en' {
  return document.documentElement.lang.toLowerCase().startsWith('de') ? 'de' : 'en';
}

export function syncDemoTheme(theme: Theme): void {
  activeFrame?.contentWindow?.postMessage({ type: 'omerta-demo-config', theme }, '*');
}

function buildDemoUrl(base: string, nonce?: number): string {
  const clean = base.endsWith('/') ? base : `${base}/`;
  const params = new URLSearchParams({
    demo: '1',
    embed: '1',
    theme: currentTheme(),
    lang: currentLang(),
  });
  if (nonce) params.set('r', String(nonce));
  return `${clean}index.html?${params.toString()}`;
}

export function initDemoPhone(): void {
  const host = document.querySelector<HTMLElement>('[data-demo-phone]');
  if (!host) return;
  const base = host.dataset.demoSrc || './app-demo/';
  const mount = host.querySelector<HTMLElement>('[data-demo-mount]');
  const poster = host.querySelector<HTMLElement>('[data-demo-poster]');
  const statusEl = host.querySelector<HTMLElement>('[data-demo-status]');
  const resetBtn = document.querySelector<HTMLButtonElement>('[data-demo-reset]');
  if (!mount) return;

  let loaded = false;

  const loadFrame = async (nonce?: number) => {
    const clean = base.endsWith('/') ? base : `${base}/`;
    const probeUrl = `${clean}version.json`;
    try {
      const res = await fetch(probeUrl);
      if (!res.ok) return;
    } catch {
      return;
    }

    const iframe = document.createElement('iframe');
    iframe.src = buildDemoUrl(base, nonce);
    iframe.title = host.dataset.demoTitle || 'Interactive Omerta mobile app demo';
    iframe.className =
      'absolute inset-0 h-full w-full border-0 opacity-0 transition-opacity duration-300';
    iframe.setAttribute('loading', 'eager');
    iframe.setAttribute('allow', 'clipboard-write');
    iframe.addEventListener('load', () => {
      iframe.classList.remove('opacity-0');
      poster?.classList.add('opacity-0', 'pointer-events-none');
      statusEl?.classList.add('hidden');
      syncDemoTheme(currentTheme());
    });

    mount.innerHTML = '';
    mount.appendChild(iframe);
    activeFrame = iframe;
  };

  const triggerOnce = () => {
    if (loaded) return;
    loaded = true;
    void loadFrame();
  };

  if ('IntersectionObserver' in window) {
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          observer.disconnect();
          triggerOnce();
        }
      },
      { rootMargin: '400px 0px' },
    );
    observer.observe(host);
  } else {
    triggerOnce();
  }

  host.addEventListener('pointerdown', triggerOnce, { once: true });

  resetBtn?.addEventListener('click', () => {
    loaded = true;
    poster?.classList.remove('opacity-0', 'pointer-events-none');
    statusEl?.classList.remove('hidden');
    void loadFrame(Date.now());
  });
}
