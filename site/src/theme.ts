import { t } from './i18n';
import { syncDemoTheme } from './demoPhone';

export type Theme = 'dark' | 'light';

const STORAGE_KEY = 'omerta.site.theme';
const THEME_COLORS: Record<Theme, string> = { dark: '#0b0e19', light: '#f8fafc' };

function currentTheme(): Theme {
  return document.documentElement.classList.contains('dark') ? 'dark' : 'light';
}

function readStoredTheme(): Theme | null {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    return saved === 'dark' || saved === 'light' ? saved : null;
  } catch {
    return null;
  }
}

export function applyTheme(theme: Theme, persist: boolean): void {
  const root = document.documentElement;
  root.classList.toggle('dark', theme === 'dark');
  root.style.colorScheme = theme;
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', THEME_COLORS[theme]);

  // Theme-aware <picture> sources (hero): force the matching screenshot regardless of OS preference.
  document.querySelectorAll<HTMLSourceElement>('source[data-theme-source]').forEach((source) => {
    source.media = source.dataset.themeSource === theme ? 'all' : 'not all';
  });

  const toggle = document.getElementById('theme-toggle');
  toggle?.setAttribute('aria-label', theme === 'dark' ? t('toLight') : t('toDark'));
  syncDemoTheme(theme);

  if (persist) {
    try {
      localStorage.setItem(STORAGE_KEY, theme);
    } catch {
      /* Storage unavailable (private mode): theme still applies for this page view. */
    }
  }
}

export function initTheme(): void {
  applyTheme(currentTheme(), false);

  document.querySelectorAll('[data-theme-toggle]').forEach((toggle) => {
    toggle.addEventListener('click', () => {
      applyTheme(currentTheme() === 'dark' ? 'light' : 'dark', true);
    });
  });

  // Follow live OS theme changes until the visitor picks a theme explicitly.
  window.matchMedia?.('(prefers-color-scheme: light)').addEventListener('change', (event) => {
    if (readStoredTheme() === null) {
      applyTheme(event.matches ? 'light' : 'dark', false);
    }
  });
}
