import { describe, expect, it } from "vitest";
import { categoryIcon, txKind, txVisual } from "./txVisual";

const tx = (over: Partial<{ amount_minor: number; is_internal_transfer: boolean; remittance_info: string; counterparty_name: string }>) => ({
  amount_minor: -1000,
  is_internal_transfer: false,
  remittance_info: "",
  counterparty_name: "",
  ...over,
});

describe("transaction visuals", () => {
  it("classifies the kind of booking", () => {
    expect(txKind(tx({ is_internal_transfer: true }))).toBe("transfer");
    expect(txKind(tx({ amount_minor: 5000 }))).toBe("income");
    expect(txKind(tx({ remittance_info: "POS Purchase Card 4821" }))).toBe("card");
    expect(txKind(tx({ remittance_info: "SEPA-Lastschrift Mandat 123" }))).toBe("debit");
    expect(txKind(tx({ remittance_info: "Dauerauftrag Miete" }))).toBe("transfer_out");
    expect(txKind(tx({ remittance_info: "Vitamins" }))).toBe("payment");
  });

  it("uses the stored category icon, else a name hint", () => {
    expect(categoryIcon({ name: "Groceries", icon: "shopping-cart" })).toBe("shopping-cart");
    expect(categoryIcon({ name: "Lebensmittel & Drogerie", icon: "" })).toBe("shopping-cart");
    expect(categoryIcon({ name: "Versicherungen" })).toBe("shield");
    expect(categoryIcon({ name: "Hobby" })).toBeUndefined();
  });

  it("prefers the category and keeps its colour", () => {
    expect(txVisual(tx({ remittance_info: "Card" }), { name: "Dining", icon: "utensils", color: "#f97316" })).toEqual({
      icon: "utensils",
      color: "#f97316",
      kind: "card",
    });
    expect(txVisual(tx({ remittance_info: "Card" }), { name: "Hobby" }).icon).toBe("credit-card");
    expect(txVisual(tx({ is_internal_transfer: true }), { name: "Groceries", icon: "shopping-cart" }).icon).toBe("arrow-left-right");
  });
});
