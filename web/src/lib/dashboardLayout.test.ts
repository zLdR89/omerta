import { describe, expect, it } from "vitest";
import {
  DASH_CARDS,
  DASH_SECTIONS,
  moveCard,
  moveSection,
  normaliseLayout,
  sectionRows,
  toggleCard,
  toggleSection,
} from "./dashboardLayout";

describe("dashboard layout", () => {
  it("repairs stored layouts", () => {
    expect(normaliseLayout(undefined).order).toEqual(DASH_SECTIONS);
    const l = normaliseLayout({ v: 3, order: ["recent", "bogus" as never, "recent"], hidden: ["kpis", "x" as never] });
    expect(l.order[0]).toBe("recent");
    expect(l.order).toHaveLength(DASH_SECTIONS.length);
    expect(l.hidden).toEqual(["kpis"]);
    expect(l.cards).toEqual(DASH_CARDS);
  });

  it("gives old layouts the new order but keeps hidden sections", () => {
    const l = normaliseLayout({ order: ["recent", "alerts"], hidden: ["recent"] } as never);
    expect(l.order).toEqual(DASH_SECTIONS);
    expect(l.hidden).toEqual(["recent"]);
  });

  it("moves and hides sections and cards", () => {
    const l = normaliseLayout(undefined);
    expect(moveSection(l, "recent", -1).order.slice(-2)).toEqual(["recent", "wealth"]);
    expect(moveSection(l, "alerts", -1)).toBe(l);
    expect(toggleSection(toggleSection(l, "wealth"), "wealth").hidden).toEqual([]);
    expect(moveCard(l, "contracts", 0).cards[0]).toBe("contracts");
    expect(moveCard(l, "free", 0)).toBe(l);
    expect(toggleCard(l, "month").hiddenCards).toEqual(["month"]);
  });

  it("pairs neighbouring half sections", () => {
    expect(sectionRows(DASH_SECTIONS)).toEqual([["alerts"], ["kpis"], ["accounts", "upcoming"], ["wealth", "recent"]]);
    expect(sectionRows(["kpis", "upcoming", "alerts", "recent"])).toEqual([["kpis"], ["upcoming"], ["alerts"], ["recent"]]);
  });
});
