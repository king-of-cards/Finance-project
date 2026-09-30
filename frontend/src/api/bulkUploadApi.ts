// src/api/bulkUploadApi.ts
//
// >>> EDIT THESE THREE THINGS to match your project <<<
// 1. API_BASE   - the same base URL your salesPurchaseApi.ts uses
// 2. ROUTES     - the exact paths you registered in router.go
// 3. authHeaders() - copy however salesPurchaseApi.ts sends the login token

// Already ends in /api (http://localhost:8000/api), so ROUTES below do not repeat it.
import { getPurchaseData, getSalesData } from "./salesPurchaseApi";
const API_BASE = import.meta.env.VITE_API_BASE_URL ?? "";

export type BulkKind = "sales" | "purchase";

const ROUTES: Record<BulkKind, { upload: string; template: string; export: string }> = {
  sales: {
    upload: "/sales-data/bulk",
    template: "/sales-data/template",
    export: "/sales-data/export",
  },
  purchase: {
    upload: "/purchase-data/bulk",
    template: "/purchase-data/template",
    export: "/purchase-data/export",
  },
};

function authHeaders(): Record<string, string> {
  const token = localStorage.getItem("token"); // <- change the key if yours differs
  return token ? { Authorization: `Bearer ${token}` } : {};
}

export interface RowError {
  row: number; // 0 = whole-file problem, 1 = header row
  message: string;
}

export interface BulkResult {
  dry_run: boolean;
  total_rows: number;
  valid_rows: number;
  inserted: number;
  ignored_columns?: string[];
  error_count: number;
  errors?: RowError[];
}

async function readError(res: Response): Promise<string> {
  try {
    const body = await res.json();
    return body.error ?? body.message ?? `Request failed (${res.status})`;
  } catch {
    return `Request failed (${res.status})`;
  }
}

// dryRun = true  -> only checks the file, saves nothing
// dryRun = false -> saves everything (or nothing, if any row is bad)
export async function uploadBulk(
  kind: BulkKind,
  file: File,
  opts: { dryRun: boolean; supplier?: string }
): Promise<BulkResult> {
  const form = new FormData();
  form.append("file", file);
  if (opts.supplier) form.append("supplier", opts.supplier);

  // The Go handler reads dry_run from the URL (?dry_run=true), not from the form.
  const res = await fetch(`${API_BASE}${ROUTES[kind].upload}?dry_run=${opts.dryRun}`, {
    method: "POST",
    headers: authHeaders(), // do NOT set Content-Type: the browser sets it for FormData
    body: form,
  });

  // The server answers 200 (ok) or 422 (file has errors) with the same JSON body.
  if (res.ok || res.status === 422) return res.json();
  throw new Error(await readError(res));
}

export async function downloadTemplate(kind: BulkKind): Promise<void> {
  const res = await fetch(`${API_BASE}${ROUTES[kind].template}`, { headers: authHeaders() });
  if (!res.ok) throw new Error(await readError(res));

  const type = res.headers.get("Content-Type") ?? "";
  if (!type.includes("spreadsheetml")) {
    throw new Error(`The server did not send an Excel file (got "${type || "unknown"}"). Check the API address and that the backend was restarted.`);
  }

  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${kind}-upload-template.xlsx`;
  a.click();
  URL.revokeObjectURL(url);
}


export interface ExportFilters {
  supplier?: string;
  from?: string;
  to?: string;
  search?: string;
}

// Downloads an .xlsx of the rows that match the filters (no filters = everything).
export async function exportData(kind: BulkKind, filters: ExportFilters): Promise<void> {
  const qs = new URLSearchParams();
  Object.entries(filters).forEach(([k, v]) => {
    if (v) qs.set(k, v);
  });
  const query = qs.toString();

  const res = await fetch(`${API_BASE}${ROUTES[kind].export}${query ? `?${query}` : ""}`, {
    headers: authHeaders(),
  });
  if (!res.ok) throw new Error(await readError(res));

  const type = res.headers.get("Content-Type") ?? "";
  if (!type.includes("spreadsheetml")) {
    throw new Error(`The server did not send an Excel file (got "${type || "unknown"}").`);
  }

  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${kind}-data-${new Date().toISOString().slice(0, 10)}.xlsx`;
  a.click();
  URL.revokeObjectURL(url);
}


// ---------- CSV export ----------
// Built in the browser from the same list API the tables use, so it needs no
// new backend route. Downloads every row that matches the filters (all pages).

const CSV_COLUMNS: Record<BulkKind, [key: string, header: string][]> = {
  sales: [
    ["order_no", "Order no"],
    ["order_date", "Order date"],
    ["invoice_no", "Invoice no"],
    ["invoice_date", "Invoice date"],
    ["dealer_name", "Dealer"],
    ["city", "City"],
    ["supplier_name", "Supplier"],
    ["region", "Region"],
    ["branch", "Branch"],
    ["item_code", "Item code"],
    ["qty", "Qty"],
    ["selling_price", "Selling price"],
    ["discount", "Discount"],
    ["total_amt", "Total amount"],
    ["remarks", "Remarks"],
  ],
  purchase: [
    ["invoice_no", "Invoice no"],
    ["invoice_date", "Invoice date"],
    ["supplier_name", "Supplier"],
    ["region", "Region"],
    ["vendor_code", "Vendor code"],
    ["transporter_name", "Transporter"],
    ["linked_order_no", "Linked order"],
    ["linked_dealer_name", "Linked dealer"],
    ["qty", "Qty"],
    ["cost_price", "Cost price"],
    ["total_cost", "Total cost"],
    ["other_charges", "Other charges"],
    ["total_excl_gst", "Total excl. GST"],
    ["total_incl_gst", "Total incl. GST"],
    ["total_amount", "Total amount"],
    ["remarks", "Remarks"],
  ],
};

const CSV_PAGE_SIZE = 100;
const CSV_MAX_PAGES = 200; // safety limit (about 20,000 rows)

async function fetchAllRows(kind: BulkKind, f: ExportFilters): Promise<Record<string, unknown>[]> {
  const base = {
    supplier: f.supplier || undefined,
    from: f.from || undefined,
    to: f.to || undefined,
    search: f.search || undefined,
    limit: CSV_PAGE_SIZE,
  };
  const rows: Record<string, unknown>[] = [];
  let page = 1;
  let totalPages = 1;
  while (page <= totalPages) {
    const res =
      kind === "sales"
        ? await getSalesData({ ...base, page })
        : await getPurchaseData({ ...base, page });
    rows.push(...(res.records as unknown as Record<string, unknown>[]));
    totalPages = res.total_pages;
    if (totalPages > CSV_MAX_PAGES) {
      throw new Error("Too many rows for a CSV export. Narrow the filters, or use the Excel export.");
    }
    page++;
  }
  return rows;
}

function csvCell(key: string, v: unknown): string {
  if (v == null) return "";
  const isDate = key.endsWith("_date");
  let s = isDate ? String(v).slice(0, 10) : String(v);
  // Text starting with = + - @ can run as a formula in Excel; a leading ' makes it plain text.
  if (typeof v === "string" && !isDate && /^[=+\-@]/.test(s)) s = `'${s}`;
  return /[",\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

export async function exportCsv(kind: BulkKind, filters: ExportFilters): Promise<void> {
  const rows = await fetchAllRows(kind, filters);
  if (rows.length === 0) {
    throw new Error("No rows match the current filters, so there is nothing to export.");
  }
  const cols = CSV_COLUMNS[kind];
  const lines = [
    cols.map(([, header]) => header).join(","),
    ...rows.map((r) => cols.map(([key]) => csvCell(key, r[key])).join(",")),
  ];
  // The \uFEFF at the start lets Excel read names and ₹ correctly.
  const blob = new Blob(["\uFEFF" + lines.join("\r\n")], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${kind}-data-${new Date().toISOString().slice(0, 10)}.csv`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
