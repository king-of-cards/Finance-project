export interface DashboardFilters {
  vendorId?: string; // supplier name
  from?: string;
  to?: string;
}

// Mirrors db.KPIs (Go) json tags.
export interface DashboardKPIs {
  total_orders: number; // distinct sales order_no
  total_spend: number; // SUM(purchase_data.total_cost)
  active_vendors: number;
  avg_margin_pct: number; // profit / cost * 100 over OK orders

  total_sales: number;
  total_qty_sold: number;
  total_qty_purchased: number;
  total_other_charges: number;
  total_gst: number;
  gross_margin: number; // profit
  margin_orders_counted: number;
  margin_orders_excluded: number;
  unlinked_sales_rows: number;

  // Always 0 from the backend now (no approval/payment/delivery data).
  pending_approvals: number;
  overdue_orders: number;
  total_paid: number;
  avg_delivery_days: number;
}

export interface ChartPoint {
  label: string;
  value: number;
}

export interface RecentSale {
  id: number;
  supplier_name: string;
  order_no: string | null;
  order_date: string | null;
  invoice_no: string | null;
  dealer_name: string | null;
  city: string | null;
  qty: number | null;
  total_amt: number | null;
}

export interface RecentPurchase {
  id: number;
  supplier_name: string;
  invoice_no: string | null;
  invoice_date: string | null;
  vendor_code: string | null;
  qty: number | null;
  transporter_name: string | null;
  total_cost: number | null;
}

// Mirrors db.DashboardOverview (Go).
export interface DashboardOverview {
  kpis: DashboardKPIs;

  monthly_value: ChartPoint[]; // purchases by month
  vendor_wise_spend: ChartPoint[]; // purchases by supplier (top 10)
  landing_cost_trend: ChartPoint[]; // total_cost + other_charges by month
  margin_trend: ChartPoint[]; // margin % by month
  transport_trend: ChartPoint[]; // other_charges by month

  sales_by_month: ChartPoint[];
  margin_by_vendor: ChartPoint[]; // margin %

  recent_sales: RecentSale[];
  recent_purchases: RecentPurchase[];
}