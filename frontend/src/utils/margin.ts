// src/utils/margin.ts
// ONE place for the margin rules. Used by the Excel export and the detail popup.

export const r2n = (x: number) => Math.round(x * 100) / 100;

export type CostFields = {
  total_cost: number | null;
  other_charges: number | null;
  total_excl_gst: number | null;
};

/** Cost of ONE purchase row, excluding GST. null = cost missing. */
export function purchaseCost(p: CostFields): number | null {
  if (p.total_cost != null) return r2n(p.total_cost + (p.other_charges ?? 0));
  if (p.total_excl_gst != null) return p.total_excl_gst;
  return null;
}

/** profit = sales - cost; margin % = profit / cost * 100 */
export function marginOf(sales: number, cost: number) {
  const profit = r2n(sales - cost);
  return { profit, margin: cost ? (profit / cost) * 100 : null };
}

export type OrderLineInput = { sale: { total_amt: number | null }; purchases: CostFields[] };

export const STATUS_NOTE: Record<string, string> = {
  "Sample / no-order cost": "This line has no order number (sample), so profit and margin are not worked out.",
  "No purchase linked": "No purchase is linked to this order yet, so there is no cost to compare against.",
  "Some cards have no purchase": "At least one card line of this order has no linked purchase, so profit and margin are not worked out.",
  "Some purchases have no cost": "A linked purchase has no cost (total cost / excl. GST). Fill it in below to see profit and margin.",
  "Sales total missing": "A sales line of this order has no total amount. Fill it in below to see profit and margin.",
};

/** Whole-order totals. Same rules and statuses as the Excel export. */
export function orderSummary(orderNo: string | null, lines: OrderLineInput[]) {
  const sales = lines.reduce((s, l) => s + (l.sale.total_amt ?? 0), 0);
  const salesMissing = lines.some((l) => l.sale.total_amt == null);
  const purchases = lines.flatMap((l) => l.purchases);
  let cost = 0;
  let costMissing = false;
  for (const p of purchases) {
    const c = purchaseCost(p);
    if (c == null) costMissing = true;
    else cost += c;
  }
  cost = r2n(cost);

  let status = "OK";
  if (orderNo == null) status = "Sample / no-order cost";
  else if (purchases.length === 0) status = "No purchase linked";
  else if (lines.some((l) => l.purchases.length === 0)) status = "Some cards have no purchase";
  else if (costMissing) status = "Some purchases have no cost";
  else if (salesMissing) status = "Sales total missing";

  const pm = status === "OK" ? marginOf(sales, cost) : null;
  return {
    sales: r2n(sales),
    cost,
    purchaseCount: purchases.length,
    status,
    profit: pm ? pm.profit : null,
    margin: pm ? pm.margin : null,
  };
}