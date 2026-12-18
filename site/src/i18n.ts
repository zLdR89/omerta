/** Runtime UI strings for the few labels set from JavaScript. Page copy is translated at build time (i18n/de.ts). */
const STRINGS = {
  en: {
    copy: 'Copy',
    copied: 'Copied',
    copyFallback: 'Press Ctrl+C',
    copyStatusOk: 'Commands copied to clipboard.',
    copyStatusFail: 'Copy failed. Select the text manually.',
    toLight: 'Switch to light theme',
    toDark: 'Switch to dark theme',
  },
  de: {
    copy: 'Kopieren',
    copied: 'Kopiert',
    copyFallback: 'Strg+C drücken',
    copyStatusOk: 'Befehle in die Zwischenablage kopiert.',
    copyStatusFail: 'Kopieren fehlgeschlagen. Bitte den Text manuell markieren.',
    toLight: 'Zum hellen Design wechseln',
    toDark: 'Zum dunklen Design wechseln',
  },
} as const;

export type StringKey = keyof (typeof STRINGS)['en'];

export function t(key: StringKey): string {
  const lang = document.documentElement.lang.toLowerCase().startsWith('de') ? 'de' : 'en';
  return STRINGS[lang][key];
}
