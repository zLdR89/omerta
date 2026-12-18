import { t } from './i18n';

const RESET_DELAY_MS = 2000;

async function writeClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    /* Fall through to the legacy path. */
  }
  // Legacy fallback for non-secure contexts (e.g. plain-HTTP self-hosted mirrors).
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.style.position = 'fixed';
  area.style.opacity = '0';
  document.body.appendChild(area);
  area.select();
  let ok = false;
  try {
    ok = document.execCommand('copy');
  } catch {
    ok = false;
  }
  area.remove();
  return ok;
}

/** Copies the command text of a code block, skipping `# comment` lines so pasted snippets run as-is. */
function commandText(code: HTMLElement): string {
  return (code.textContent ?? '')
    .split('\n')
    .filter((line) => !line.trimStart().startsWith('#'))
    .join('\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

export function initCopyButtons(): void {
  const status = document.getElementById('copy-status');
  document.querySelectorAll<HTMLButtonElement>('[data-copy-target]').forEach((button) => {
    const label = button.querySelector<HTMLElement>('.copy-label');
    let timer: number | undefined;
    button.addEventListener('click', async () => {
      const code = document.getElementById(button.dataset.copyTarget ?? '');
      if (!code) return;
      const ok = await writeClipboard(commandText(code));
      if (label) label.textContent = ok ? t('copied') : t('copyFallback');
      if (status) status.textContent = ok ? t('copyStatusOk') : t('copyStatusFail');
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        if (label) label.textContent = t('copy');
      }, RESET_DELAY_MS);
    });
  });
}
