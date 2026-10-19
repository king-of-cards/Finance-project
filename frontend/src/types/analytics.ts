import type { ChartPoint } from "./dashboard";

// Mirrors db.AnalyticsKPIs (Go) json tags exactly.
export interface AnalyticsKPIs {
  // Sales side
  total_orders: number;
  total_invoices: number;
  total_sales_amount: number;
  total_qty_sold: number;
  avg_selling_price: number;
  avg_discount: number; // fraction, e.g. 0.25 = 25%
  unique_dealers: number;
  unique_cities: number;
  unique_suppliers: number;

  // Purchase side
  total_purchase_rows: number;
  total_cost: number;
  total_other_charges: number;
  total_excl_gst: number;
  total_incl_gst: number;
  total_gst: number;
  total_purchase_amount: number;
  total_qty_purchased: number;
  avg_cost_price: number;
  unique_transporters: number;

  // Margin
  linked_sales_amount: number;
  linked_landed_cost: number;
  gross_margin: number;
  gross_margin_pct: number; // profit / cost * 100
  margin_orders_counted: number;
  margin_orders_excluded: number;
  unlinked_sales_rows: number;
}

// Mirrors db.AnalyticsOverview (Go).
export interface AnalyticsOverview {
  kpis: AnalyticsKPIs;

  sales_by_supplier: ChartPoint[];
  sales_by_region: ChartPoint[];
  sales_by_month: ChartPoint[];
  qty_sold_by_month: ChartPoint[];
  top_dealers: ChartPoint[];
  top_cities: ChartPoint[];
  top_items: ChartPoint[]; // value = qty

  purchase_by_supplier: ChartPoint[];
  purchase_by_month: ChartPoint[];
  gst_by_month: ChartPoint[];
  purchase_by_transporter: ChartPoint[];
  cost_breakdown: ChartPoint[];

  margin_by_supplier: ChartPoint[]; // value = margin %
}