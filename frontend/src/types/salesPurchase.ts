// Mirrors backend db.SalesRecord / db.PurchaseRecord.
// Every Go pointer field can be null in the JSON. Dates arrive as ISO strings.

export interface SalesRecord {
  id: number;
  supplier_name: string;
  region: string | null;
  branch: string | null;
  order_no: string | null;
  order_date: string | null;
  invoice_no: string | null;
  invoice_date: string | null;
  dealer_name: string | null;
  city: string | null;
  item_code: string | null;
  qty: number | null;
  selling_price: number | null;
  total_amt: number | null;
  discount: number | null;
  remarks: string | null;
  source_sheet: string;
  source_row: number;
}

export interface PurchaseRecord {
  id: number;
  sales_id: number | null;
  supplier_name: string;
  region: string | null;
  invoice_no: string | null;
  invoice_date: string | null;
  vendor_code: string | null;
  qty: number | null;
  cost_price: number | null;
  total_cost: number | null;
  other_charges: number | null;
  total_excl_gst: number | null;
  total_incl_gst: number | null;
  transporter_name: string | null;
  total_amount: number | null;
  remarks: string | null;
  source_sheet: string;
  source_row: number;
  linked_order_no: string | null;
  linked_dealer_name: string | null;
}

export interface Paginated<T> {
  records: T[];
  page: number;
  limit: number;
  total: number;
  total_pages: number;
}

export type PaginatedSalesData = Paginated<SalesRecord>;
export type PaginatedPurchaseData = Paginated<PurchaseRecord>;

export interface SalesDataFilters {
  supplier?: string;
  from?: string; // YYYY-MM-DD, filters order_date
  to?: string;
  search?: string;
}

export interface PurchaseDataFilters {
  supplier?: string;
  from?: string; // YYYY-MM-DD, filters invoice_date
  to?: string;
  search?: string;
  salesId?: number;
}