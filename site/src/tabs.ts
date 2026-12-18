/**
 * Accessible WAI-ARIA tabs (roving tabindex, arrow/Home/End keys, automatic activation).
 * Markup ships with the first panel visible, so content stays readable without JavaScript.
 */
export function initTabs(tablist: HTMLElement): void {
  const tabs = Array.from(tablist.querySelectorAll<HTMLButtonElement>('[role="tab"]'));
  if (tabs.length === 0) return;

  const panelFor = (tab: HTMLButtonElement): HTMLElement | null => {
    const id = tab.getAttribute('aria-controls');
    return id ? document.getElementById(id) : null;
  };

  const select = (next: HTMLButtonElement, focus: boolean): void => {
    for (const tab of tabs) {
      const selected = tab === next;
      tab.setAttribute('aria-selected', String(selected));
      tab.tabIndex = selected ? 0 : -1;
      const panel = panelFor(tab);
      if (panel) panel.hidden = !selected;
    }
    if (focus) {
      next.focus();
      next.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
  };

  const vertical = () => tablist.getAttribute('aria-orientation') === 'vertical' && window.matchMedia('(min-width: 1024px)').matches;

  tabs.forEach((tab, index) => {
    tab.addEventListener('click', () => select(tab, false));
    tab.addEventListener('keydown', (event) => {
      const prevKeys = vertical() ? ['ArrowUp', 'ArrowLeft'] : ['ArrowLeft', 'ArrowUp'];
      const nextKeys = vertical() ? ['ArrowDown', 'ArrowRight'] : ['ArrowRight', 'ArrowDown'];
      let target: HTMLButtonElement | undefined;
      if (nextKeys.includes(event.key)) target = tabs[(index + 1) % tabs.length];
      else if (prevKeys.includes(event.key)) target = tabs[(index - 1 + tabs.length) % tabs.length];
      else if (event.key === 'Home') target = tabs[0];
      else if (event.key === 'End') target = tabs[tabs.length - 1];
      if (target) {
        event.preventDefault();
        select(target, true);
      }
    });
  });
}
