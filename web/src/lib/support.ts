import type { Locale } from '../i18n/context';

const SITE_URL = 'https://zldr89.github.io/omerta';

/** Support section of the project website, which lists the ways to support Omerta. A plain link, never preloaded. */
export function supportUrl(locale: Locale): string {
  return `${SITE_URL}/${locale === 'de' ? 'de/' : ''}#support`;
}
