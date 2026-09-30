import { apiJson } from "./httpClient";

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

export interface SalesFilters {
  supplier?: string;
  from?: string; // YYYY-MM-DD, filters order_date
  to?: string;
  search?: string;
  page?: number;
  limit?: number;
}

export interface PurchaseFilters extends SalesFilters {
  sales_id?: number; // purchases linked to one sale (from/to filter invoice_date here)
}

// Builds "?a=1&b=2" and skips empty values
function toQuery(params: object): string {
  const qs = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== "") {
      qs.append(key, String(value));
    }
  });
  const s = qs.toString();
  return s ? `?${s}` : "";
}

// ---------- Read ----------

export function getSalesData(filters: SalesFilters = {}) {
  return apiJson<Paginated<SalesRecord>>(
    `/sales-data${toQuery(filters)}`,
    {},
    "Failed to load sales data"
  );
}

export function getPurchaseData(filters: PurchaseFilters = {}) {
  // Backend query param is "salesId"
  const { sales_id, ...rest } = filters;
  return apiJson<Paginated<PurchaseRecord>>(
    `/purchase-data${toQuery({ ...rest, salesId: sales_id })}`,
    {},
    "Failed to load purchase data"
  );
}

// ---------- Input types ----------

// Everything the edit cards can change. A null value clears a nullable field.
export type SalesUpdate = Partial<Omit<SalesRecord, "id" | "source_sheet" | "source_row">>;

export type PurchaseUpdate = Partial<
  Omit<PurchaseRecord, "id" | "source_sheet" | "source_row" | "linked_order_no" | "linked_dealer_name">
>;

// Everything the backend accepts on create / update. Only supplier_name is required.
export type SalesInput = { supplier_name: string } & Partial<
  Omit<SalesRecord, "id" | "supplier_name" | "source_sheet" | "source_row">
>;

export type PurchaseInput = { supplier_name: string } & Partial<
  Omit<
    PurchaseRecord,
    "id" | "supplier_name" | "source_sheet" | "source_row" | "linked_order_no" | "linked_dealer_name"
  >
>;

// ---------- Payload builders ----------
// The backend PUT replaces the whole record, so we always send every editable
// field: the current values merged with the user's changes.

// "2026-09-15T00:00:00Z" -> "2026-09-15" (backend expects YYYY-MM-DD)
const dateOnly = (v: string | null | undefined) => (v ? v.slice(0, 10) : null);

function salesPayload(base: SalesRecord, changes: SalesUpdate = {}): SalesInput {
  const m = { ...base, ...changes };
  return {
    supplier_name: m.supplier_name,
    region: m.region,
    branch: m.branch,
    order_no: m.order_no,
    order_date: dateOnly(m.order_date),
    invoice_no: m.invoice_no,
    invoice_date: dateOnly(m.invoice_date),
    dealer_name: m.dealer_name,
    city: m.city,
    item_code: m.item_code,
    qty: m.qty,
    selling_price: m.selling_price,
    total_amt: m.total_amt,
    discount: m.discount,
    remarks: m.remarks,
  };
}

function purchasePayload(base: PurchaseRecord, changes: PurchaseUpdate = {}): PurchaseInput {
  const m = { ...base, ...changes };
  return {
    sales_id: m.sales_id,
    supplier_name: m.supplier_name,
    region: m.region,
    invoice_no: m.invoice_no,
    invoice_date: dateOnly(m.invoice_date),
    vendor_code: m.vendor_code,
    qty: m.qty,
    cost_price: m.cost_price,
    total_cost: m.total_cost,
    other_charges: m.other_charges,
    total_excl_gst: m.total_excl_gst,
    total_incl_gst: m.total_incl_gst,
    transporter_name: m.transporter_name,
    total_amount: m.total_amount,
    remarks: m.remarks,
  };
}

// ---------- Create ----------

export function createSalesRecord(input: SalesInput) {
  return apiJson<SalesRecord>(
    "/sales-data",
    { method: "POST", body: JSON.stringify(input) },
    "Failed to create sales record"
  );
}

export function createPurchaseRecord(input: PurchaseInput) {
  return apiJson<PurchaseRecord>(
    "/purchase-data",
    { method: "POST", body: JSON.stringify(input) },
    "Failed to create purchase record"
  );
}

// ---------- Update ----------
// Pass the CURRENT record plus the changes, so untouched fields are preserved.

export function updateSalesRecord(current: SalesRecord, changes: SalesUpdate) {
  return apiJson<SalesRecord>(
    `/sales-data/${current.id}`,
    { method: "PUT", body: JSON.stringify(salesPayload(current, changes)) },
    "Failed to save sales record"
  );
}

export function updatePurchaseRecord(current: PurchaseRecord, changes: PurchaseUpdate) {
  return apiJson<PurchaseRecord>(
    `/purchase-data/${current.id}`,
    { method: "PUT", body: JSON.stringify(purchasePayload(current, changes)) },
    "Failed to save purchase record"
  );
}

// ---------- Delete ----------

export function deleteSalesRecord(id: number) {
  return apiJson<{ deleted: boolean }>(
    `/sales-data/${id}`,
    { method: "DELETE" },
    "Failed to delete sales record"
  );
}

export function deletePurchaseRecord(id: number) {
  return apiJson<{ deleted: boolean }>(
    `/purchase-data/${id}`,
    { method: "DELETE" },
    "Failed to delete purchase record"
  );
}