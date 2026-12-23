import type { CombinedView, ViewCategory, Category, ViewSource, WorkspaceKind } from './api';
import type { TranslationDict } from '../i18n/en';

/** What a source is called: the workspace's name, or whose shared accounts these are. */
export function sourceName(src: ViewSource | undefined, t: TranslationDict): string {
  if (!src) return '';
  return src.kind === 'share' ? t.sharing.sharedBy.replace('{name}', src.shared_by || '') : src.name || '';
}

export function viewName(v: CombinedView, t: TranslationDict): string {
  return v.name || t.view.total;
}

export function sourceKind(src: ViewSource): WorkspaceKind | 'share' {
  return src.kind === 'share' ? 'share' : ((src.workspace_kind as WorkspaceKind) ?? 'personal');
}

/** Merged categories look like the ones of a workspace; names stay translatable. */
export function asCategory(c?: ViewCategory): Category | undefined {
  return c && ({ id: c.key, name: c.name, icon: c.icon, color: c.color, is_system: true } as Category);
}

/**
 * Which view to show when the app opens: the one of this tab (`''` = a workspace was
 * chosen), else the start view, but never in place of a page someone linked to.
 */
export function pickView(views: CombinedView[], chosen: string | null, path: string): CombinedView | null {
  if (chosen !== null) return views.find((v) => v.id === chosen) ?? null;
  return path === '/' ? (views.find((v) => v.start) ?? null) : null;
}
