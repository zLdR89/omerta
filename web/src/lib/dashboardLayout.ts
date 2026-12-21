export type DashSectionId = "alerts" | "kpis" | "wealth" | "accounts" | "upcoming" | "recent";
export type DashCardId = "free" | "month" | "wealth" | "emergency" | "contracts";

/** Budgets sit next to the upcoming costs, accounts next to the latest bookings. */
export const DASH_SECTIONS: DashSectionId[] = ["alerts", "kpis", "accounts", "upcoming", "wealth", "recent"];
export const DASH_CARDS: DashCardId[] = ["free", "month", "wealth", "emergency", "contracts"];
/** Sections that take half a row and pair up with a neighbouring half section. */
export const HALF_SECTIONS: DashSectionId[] = ["wealth", "upcoming", "accounts", "recent"];

const LAYOUT_VERSION = 3;

export interface DashLayout {
  v?: number;
  order: DashSectionId[];
  hidden: DashSectionId[];
  cards: DashCardId[];
  hiddenCards: DashCardId[];
}

export const DEFAULT_DASH_LAYOUT: DashLayout = {
  v: LAYOUT_VERSION,
  order: DASH_SECTIONS,
  hidden: [],
  cards: DASH_CARDS,
  hiddenCards: [],
};

function repairList<T extends string>(raw: readonly string[] | undefined, known: readonly T[]): T[] {
  const set = new Set<string>(known);
  const out = [...new Set((raw || []).filter((id): id is T => set.has(id)))];
  for (const id of known) if (!out.includes(id)) out.push(id);
  return out;
}

function repairHidden<T extends string>(raw: readonly string[] | undefined, known: readonly T[]): T[] {
  const set = new Set<string>(known);
  return [...new Set((raw || []).filter((id): id is T => set.has(id)))];
}

/**
 * Repairs a stored layout: drops unknown entries and appends ones added since. Layouts from
 * before version 2 get the new default section order (their hidden sections are kept).
 */
export function normaliseLayout(raw: Partial<DashLayout> | null | undefined): DashLayout {
  const current = raw?.v === LAYOUT_VERSION;
  return {
    v: LAYOUT_VERSION,
    order: current ? repairList(raw?.order, DASH_SECTIONS) : [...DASH_SECTIONS],
    hidden: repairHidden(raw?.hidden, DASH_SECTIONS),
    cards: repairList(raw?.cards, DASH_CARDS),
    hiddenCards: repairHidden(raw?.hiddenCards, DASH_CARDS),
  };
}

function move<T>(list: T[], id: T, to: number): T[] | null {
  const from = list.indexOf(id);
  if (from < 0 || to < 0 || to >= list.length || from === to) return null;
  const next = [...list];
  next.splice(from, 1);
  next.splice(to, 0, id);
  return next;
}

export function moveSection(layout: DashLayout, id: DashSectionId, delta: -1 | 1): DashLayout {
  const order = move(layout.order, id, layout.order.indexOf(id) + delta);
  return order ? { ...layout, order } : layout;
}

export function toggleSection(layout: DashLayout, id: DashSectionId): DashLayout {
  const hidden = layout.hidden.includes(id) ? layout.hidden.filter((h) => h !== id) : [...layout.hidden, id];
  return { ...layout, hidden };
}

/** Moves a KPI card to an absolute position (drag and drop) or by one step (buttons). */
export function moveCard(layout: DashLayout, id: DashCardId, to: number): DashLayout {
  const cards = move(layout.cards, id, to);
  return cards ? { ...layout, cards } : layout;
}

export function toggleCard(layout: DashLayout, id: DashCardId): DashLayout {
  const hiddenCards = layout.hiddenCards.includes(id)
    ? layout.hiddenCards.filter((h) => h !== id)
    : [...layout.hiddenCards, id];
  return { ...layout, hiddenCards };
}

/**
 * Groups visible sections into rows: two neighbouring half sections share a row,
 * everything else takes a full row.
 */
export function sectionRows(visible: DashSectionId[]): DashSectionId[][] {
  const rows: DashSectionId[][] = [];
  for (let i = 0; i < visible.length; i++) {
    const id = visible[i];
    const next = visible[i + 1];
    if (HALF_SECTIONS.includes(id) && next && HALF_SECTIONS.includes(next)) {
      rows.push([id, next]);
      i++;
    } else {
      rows.push([id]);
    }
  }
  return rows;
}
