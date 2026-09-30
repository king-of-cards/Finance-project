import * as XLSX from "xlsx";
import { Fragment, useEffect, useRef, useState } from "react";
import {
  Search,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  TrendingUp,
  ShoppingCart,
  Upload,
  Download,
  Maximize2,
  Minimize2,
} from "lucide-react";
import DashboardLayout from "../../layouts/DashboardLayout";
import { getPurchaseData, getSalesData } from "../../api/salesPurchaseApi";
import type { PurchaseRecord, SalesRecord } from "../../api/salesPurchaseApi";
import { getVendors } from "../../api/vendorApi";
import RecordDetailModal from "../../components/RecordDetailModal";
import BulkUploadModal from "../../components/BulkUploadModal";
import { exportCsv, exportData } from "../../api/bulkUploadApi";
import type { BulkKind } from "../../api/bulkUploadApi";
import type { Vendor } from "../../types/vendor";

const currency = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

const money = (v: number | null) => (v == null ? "—" : currency.format(v));
const dateText = (v: string | null) =>
  v
    ? new Date(v).toLocaleDateString("en-IN", { day: "2-digit", month: "short", year: "numeric" })
    : "—";

const LIMIT = 10;

// One sales order and the purchases linked to it (shown together on one row)
interface OrderRow {
  sale: SalesRecord;
  purchases: PurchaseRecord[];
}

const EXPORT_OPTIONS: { kind: BulkKind; format: "csv" | "xlsx"; label: string }[] = [
  { kind: "sales", format: "csv", label: "Sales as CSV" },
  { kind: "sales", format: "xlsx", label: "Sales as Excel" },
  { kind: "purchase", format: "csv", label: "Purchases as CSV" },
  { kind: "purchase", format: "xlsx", label: "Purchases as Excel" },
];

// Sales = green, Purchase = orange. Each side also has its own icon and label,
// so the difference does not depend on color alone.
const THEME = {
  sales: {
    header: "bg-emerald-50 border-b border-emerald-200",
    title: "text-emerald-900",
    thead: "bg-emerald-50 text-emerald-700",
    pagerBtn: "border-emerald-200 text-emerald-800 hover:bg-emerald-50",
  },
  purchase: {
    header: "bg-orange-50 border-b border-orange-200",
    title: "text-orange-900",
    thead: "bg-orange-50 text-orange-700",
    pagerBtn: "border-orange-200 text-orange-800 hover:bg-orange-50",
  },
};

type Theme = (typeof THEME)["sales"];

function Pager({
  total_pages,
  page,
  setPage,
  theme,
}: {
  total_pages: number;
  page: number;
  setPage: (fn: (p: number) => number) => void;
  theme: Theme;
}) {
  return (
    <div className="flex items-center justify-between px-4 py-3 border-t border-gray-200 text-sm text-gray-500">
      <span>
        Page {page} of {total_pages}
      </span>
      <div className="flex gap-2">
        <button
          onClick={() => setPage((p) => Math.max(1, p - 1))}
          disabled={page <= 1}
          className={`flex items-center gap-1 border rounded-lg px-3 py-1.5 disabled:opacity-40 ${theme.pagerBtn}`}
        >
          <ChevronLeft size={14} /> Prev
        </button>
        <button
          onClick={() => setPage((p) => Math.min(total_pages, p + 1))}
          disabled={page >= total_pages}
          className={`flex items-center gap-1 border rounded-lg px-3 py-1.5 disabled:opacity-40 ${theme.pagerBtn}`}
        >
          Next <ChevronRight size={14} />
        </button>
      </div>
    </div>
  );
}

export default function VendorEntries() {
  // Filters
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [supplier, setSupplier] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [vendors, setVendors] = useState<Vendor[]>([]);

  // Header cells the "Jump to" buttons scroll to
  const salesRef = useRef<HTMLTableCellElement>(null);
  const purchaseRef = useRef<HTMLTableCellElement>(null);
  const jumpTo = (el: HTMLElement | null) =>
    el?.scrollIntoView({ behavior: "smooth", inline: "start", block: "nearest" });

  // One page of sales orders, each with the purchases linked to it
  const [page, setPage] = useState(1);
  const [data, setData] = useState<{ total: number; total_pages: number; rows: OrderRow[] } | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Row popup + a counter that reloads the table after an edit or upload
  const [refresh, setRefresh] = useState(0);
  const [selected, setSelected] = useState<
    { kind: "sales"; record: SalesRecord } | { kind: "purchase"; record: PurchaseRecord } | null
  >(null);

  // Which upload popup is open (null = none)
  const [bulkKind, setBulkKind] = useState<BulkKind | null>(null);

  // Table full screen on / off
  const [tableFull, setTableFull] = useState(false);

  // Export uses whatever filters are set on the page right now
  const [exportOpen, setExportOpen] = useState(false);
  const [exporting, setExporting] = useState<string | null>(null);
  const [exportError, setExportError] = useState<string | null>(null);
  const runExport = async (kind: BulkKind, format: "csv" | "xlsx") => {
    setExportOpen(false);
    setExporting(`${kind}-${format}`);
    setExportError(null);
    try {
      const filters = { supplier, from, to, search: debouncedSearch };
      if (format === "csv") await exportCsv(kind, filters);
      else await exportData(kind, filters);
    } catch (e) {
      setExportError(e instanceof Error ? e.message : "Export failed");
        } finally {
      setExporting(null);
    }
  };

  const exportCombined = async () => {
    setExportOpen(false);
    setExporting("combined");
    setExportError(null);
    try {
      const base = {
        supplier: supplier || undefined,
        from: from || undefined,
        to: to || undefined,
        search: debouncedSearch || undefined,
      };

      // 1. Every sales order matching the filters, each with ALL its linked purchases
      const all: OrderRow[] = [];
      let pg = 1;
      let totalPages = 1;
      do {
        const res = await getSalesData({ ...base, page: pg, limit: 100 });
        totalPages = res.total_pages;
        const chunk = await Promise.all(
          res.records.map(async (sale) => ({
            sale,
            purchases: (await getPurchaseData({ sales_id: sale.id, limit: 100 })).records,
          }))
        );
        all.push(...chunk);
        pg++;
      } while (pg <= totalPages);

      // 2. Columns: [header, value getter]
      type R = Record<string, unknown>;
      const d = (x: unknown) => (x ? String(x).slice(0, 10) : "");
      const v = (x: unknown) => (x == null ? "" : (x as string | number));

      const salesCols: [string, (r: R) => string | number][] = [
        ["ORDER NO", (r) => v(r.order_no)],
        ["ORDER DATE", (r) => d(r.order_date)],
        ["INVOICE NO", (r) => v(r.invoice_no)],
        ["INVOICE DATE", (r) => d(r.invoice_date)],
        ["DEALER", (r) => v(r.dealer_name)],
        ["CITY", (r) => v(r.city)],
        ["SUPPLIER", (r) => v(r.supplier_name)],
        ["REGION", (r) => v(r.region)],
        ["BRANCH", (r) => v(r.branch)],
        ["ITEM CODE", (r) => v(r.item_code)],
        ["QTY", (r) => v(r.qty)],
        ["SELLING PRICE", (r) => v(r.selling_price)],
        ["DISCOUNT", (r) => v(r.discount)],
        ["TOTAL AMOUNT", (r) => v(r.total_amt)],
        ["SOURCE SHEET", (r) => v(r.source_sheet)],
        ["REMARKS", (r) => v(r.remarks)],
      ];

      const gst = (r: R) => {
        const ex = r.total_excl_gst as number | null;
        const inc = r.total_incl_gst as number | null;
        return ex == null || inc == null
          ? null
          : { amount: inc - ex, pct: ex > 0 ? ((inc - ex) / ex) * 100 : null };
      };

      const purchaseCols: [string, (r: R) => string | number][] = [
        ["INVOICE NO", (r) => v(r.invoice_no)],
        ["INVOICE DATE", (r) => d(r.invoice_date)],
        ["SUPPLIER", (r) => v(r.supplier_name)],
        ["REGION", (r) => v(r.region)],
        ["VENDOR CODE", (r) => v(r.vendor_code)],
        ["TRANSPORTER", (r) => v(r.transporter_name)],
        ["LINKED ORDER", (r) => v(r.linked_order_no)],
        ["LINKED DEALER", (r) => v(r.linked_dealer_name)],
        ["QTY", (r) => v(r.qty)],
        ["COST PRICE", (r) => v(r.cost_price)],
        ["TOTAL COST", (r) => v(r.total_cost)],
        ["OTHER CHARGES", (r) => v(r.other_charges)],
        ["EXCL. GST", (r) => v(r.total_excl_gst)],
        ["INCL. GST", (r) => v(r.total_incl_gst)],
        ["GST AMOUNT", (r) => v(gst(r)?.amount != null ? Math.round(gst(r)!.amount * 100) / 100 : null)],
        ["GST %", (r) => v(gst(r)?.pct != null ? Math.round(gst(r)!.pct! * 100) / 100 : null)],
        ["TOTAL AMOUNT", (r) => v(r.total_amount)],
        ["SOURCE SHEET", (r) => v(r.source_sheet)],
        ["REMARKS", (r) => v(r.remarks)],
      ];

      const pnlHead = ["SALES TOTAL", "PURCHASE COST", "PROFIT / LOSS", "MARGIN %"];

      // Same rule as the popup: cost = total amount, else incl. GST, else total cost
      const costOf = (pu: PurchaseRecord) => pu.total_amount ?? pu.total_incl_gst ?? pu.total_cost;
      const sumCost = (list: PurchaseRecord[]) => {
        if (!list.length) return null;
        let sum = 0;
        for (const pu of list) {
          const c = costOf(pu);
          if (c == null) return null;
          sum += c;
        }
        return sum;
      };

      // 3. Build rows
      const nS = salesCols.length;
      const nP = purchaseCols.length;
      const groupRow = [
        "SALES ORDER", ...Array(nS - 1).fill(""),
        "LINKED PURCHASE", ...Array(nP - 1).fill(""),
        "PROFIT / LOSS (per order)", ...Array(pnlHead.length - 1).fill(""),
      ];
      const aoa: (string | number)[][] = [
        groupRow,
        [...salesCols.map((c) => c[0]), ...purchaseCols.map((c) => c[0]), ...pnlHead],
      ];

      const r2 = (x: number | null) => (x == null ? "" : Math.round(x * 100) / 100);

      for (const { sale, purchases } of all) {
        const saleCells = salesCols.map((c) => c[1](sale as unknown as R));
        const cost = sumCost(purchases);
        const revenue = sale.total_amt ?? null;
        const profit = revenue != null && cost != null ? revenue - cost : null;
        const margin = profit != null && revenue ? (profit / revenue) * 100 : null;

        const list: (PurchaseRecord | null)[] = purchases.length ? purchases : [null];
        list.forEach((pu, i) => {
          const purchaseCells = pu
            ? purchaseCols.map((c) => c[1](pu as unknown as R))
            : ["No purchase linked", ...Array(nP - 1).fill("")];
          // Order-level totals only on the FIRST line, so summing never double counts
          const pnl = i === 0 ? [v(revenue), r2(cost), r2(profit), r2(margin)] : ["", "", "", ""];
          aoa.push([...saleCells, ...purchaseCells, ...pnl]);
        });
      }

      // 4. Write the sheet
      const ws = XLSX.utils.aoa_to_sheet(aoa);
      ws["!merges"] = [
        { s: { r: 0, c: 0 }, e: { r: 0, c: nS - 1 } },
        { s: { r: 0, c: nS }, e: { r: 0, c: nS + nP - 1 } },
        { s: { r: 0, c: nS + nP }, e: { r: 0, c: nS + nP + pnlHead.length - 1 } },
      ];
      ws["!cols"] = aoa[1].map(() => ({ wch: 16 }));

      const wb = XLSX.utils.book_new();
      XLSX.utils.book_append_sheet(wb, ws, "Sales + Purchases");
      XLSX.writeFile(wb, `vendor-entries-${new Date().toISOString().slice(0, 10)}.xlsx`);
    } catch (e) {
      setExportError(e instanceof Error ? e.message : "Export failed");
    } finally {
      setExporting(null);
    }
  };

  useEffect(() => {
    getVendors().then(setVendors).catch(() => setVendors([]));
  }, []);

  // Esc leaves full screen (a popup on top of it handles Esc itself)
  useEffect(() => {
    if (!tableFull) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !selected && !bulkKind) setTableFull(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [tableFull, selected, bulkKind]);

  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search);
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    setPage(1);
  }, [supplier, from, to]);

  // Load one page of sales orders, then the purchases linked to each of them
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);

    (async () => {
      try {
        const res = await getSalesData({
          supplier: supplier || undefined,
          from: from || undefined,
          to: to || undefined,
          search: debouncedSearch || undefined,
          page,
          limit: LIMIT,
        });
        const rows: OrderRow[] = await Promise.all(
          res.records.map(async (sale) => ({
            sale,
            purchases: (await getPurchaseData({ sales_id: sale.id, limit: 50 })).records,
          }))
        );
        if (!cancelled) setData({ total: res.total, total_pages: res.total_pages, rows });
      } catch (err) {
        if (!cancelled) setError(err instanceof Error ? err.message : "Something went wrong");
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [supplier, from, to, debouncedSearch, page, refresh]);

  const rows = data?.rows ?? [];
  const st = THEME.sales;
  const pt = THEME.purchase;

  // Cell styles. Sales cells and purchase cells get their own hover color.
  const sCell = "px-4 py-3 bg-white hover:bg-emerald-50 cursor-pointer border-b border-gray-300 align-top";
  const pCell = (last: boolean) =>
    `px-4 py-3 bg-white hover:bg-orange-50 cursor-pointer border-b align-top ${
      last ? "border-gray-300" : "border-orange-100"
    }`;

  return (
    <DashboardLayout breadcrumb="Vendor Entries">
      <div className="p-6 pb-12">
        <div className="mb-6 flex flex-wrap items-start gap-4">
          <div className="flex-1 min-w-[260px]">
            <h1 className="text-2xl font-semibold">Vendor Entries</h1>
            <p className="text-gray-500 text-sm mt-1">
              Each sales order with its linked purchases on the same row. Click any row for full details, GST, profit
              and loss, and to edit.
            </p>
          </div>

          <div className="flex items-center gap-2">
            <button
              onClick={() => setBulkKind("sales")}
              className={`flex items-center gap-1.5 text-sm border rounded-lg px-3 py-2 bg-white ${st.pagerBtn}`}
            >
              <Upload size={14} /> Upload sales
            </button>
            <button
              onClick={() => setBulkKind("purchase")}
              className={`flex items-center gap-1.5 text-sm border rounded-lg px-3 py-2 bg-white ${pt.pagerBtn}`}
            >
              <Upload size={14} /> Upload purchases
            </button>

            <div className="relative">
              <button
                onClick={() => setExportOpen((o) => !o)}
                disabled={exporting != null}
                className="flex items-center gap-1.5 text-sm border border-gray-300 rounded-lg px-3 py-2 bg-white text-gray-800 hover:bg-gray-50 disabled:opacity-40"
              >
                <Download size={14} /> {exporting ? "Exporting…" : "Export"} <ChevronDown size={14} />
              </button>

              {exportOpen && (
                <>
                  {/* click anywhere outside to close */}
                  <div className="fixed inset-0 z-10" onClick={() => setExportOpen(false)} />
                  <div className="absolute right-0 mt-1 w-64 z-20 bg-white border border-gray-200 rounded-xl shadow-lg overflow-hidden">
                    <p className="px-3 py-2 text-[11px] text-gray-400 border-b border-gray-100">
                      Exports every row that matches the filters below, not just this page.
                    </p>
                    {EXPORT_OPTIONS.map((o) => (
                      <button
                        key={`${o.kind}-${o.format}`}
                        onClick={() => runExport(o.kind, o.format)}
                        className="flex items-center gap-2 w-full text-left text-sm px-3 py-2 hover:bg-gray-50"
                      >
                        <span
                          className={`w-2 h-2 rounded-full ${o.kind === "sales" ? "bg-emerald-500" : "bg-orange-500"}`}
                        />
                                                {o.label}
                      </button>
                    ))}
                    <button
                      onClick={exportCombined}
                      className="flex items-center gap-2 w-full text-left text-sm px-3 py-2 border-t border-gray-100 font-medium hover:bg-gray-50"
                    >
                      <span className="w-2 h-2 rounded-full bg-gradient-to-r from-emerald-500 to-orange-500" />
                      Sales + Purchases (one sheet)
                    </button>
                  </div>
                </>
              )}
            </div>
          </div>
        </div>

        {exportError && <p className="text-sm text-red-600 mb-3">{exportError}</p>}

        {/* Filters */}
        <div className="bg-white border border-gray-200 rounded-xl p-4 mb-4 flex flex-wrap items-center gap-3">
          <div className="relative flex-1 min-w-[200px]">
            <Search size={15} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
            <input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search order no, invoice no, dealer, city, item code…"
              className="w-full pl-9 pr-3 py-2 text-sm border border-gray-200 rounded-lg"
            />
          </div>

          <select
            value={supplier}
            onChange={(e) => setSupplier(e.target.value)}
            className="text-sm border border-gray-200 rounded-lg px-3 py-2"
          >
            <option value="">Vendor: All</option>
            {vendors.map((v) => (
              <option key={v.vendor_id} value={v.name}>
                {v.name}
              </option>
            ))}
          </select>

          <label className="flex items-center gap-2 text-sm text-gray-500">
            From
            <input
              type="date"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
              className="text-sm border border-gray-200 rounded-lg px-3 py-2 text-gray-900"
            />
          </label>
          <label className="flex items-center gap-2 text-sm text-gray-500">
            To
            <input
              type="date"
              value={to}
              onChange={(e) => setTo(e.target.value)}
              className="text-sm border border-gray-200 rounded-lg px-3 py-2 text-gray-900"
            />
          </label>
        </div>

        {/* Quick jump buttons for mouse users */}
        <div className="flex items-center gap-2 mb-3 text-sm">
          <span className="text-gray-500">Jump to:</span>
          <button
            onClick={() => jumpTo(salesRef.current)}
            className={`px-3 py-1.5 rounded-lg border ${st.pagerBtn}`}
          >
            Sales
          </button>
          <button
            onClick={() => jumpTo(purchaseRef.current)}
            className={`px-3 py-1.5 rounded-lg border ${pt.pagerBtn}`}
          >
            Purchase
          </button>
          <span className="text-gray-400 ml-2">Use the scroll bar at the bottom, or hold Shift and scroll.</span>
        </div>

        {/* One table: every sales order with its own linked purchases on the same row */}
        <div
          className={
            tableFull
              ? "fixed inset-0 z-40 bg-white flex flex-col"
              : "border border-gray-200 rounded-xl overflow-hidden"
          }
        >
          <div className="flex items-center justify-between gap-3 px-4 py-2 border-b border-gray-200 bg-white">
            <p className="text-sm text-gray-500">
              {data
                ? `${data.total} sales order${data.total === 1 ? "" : "s"}. Linked purchases are on the same row; scroll right to see them.`
                : ""}
            </p>
            <button
              onClick={() => setTableFull((f) => !f)}
              className="flex items-center gap-1.5 text-sm border border-gray-300 rounded-lg px-3 py-1.5 bg-white text-gray-800 hover:bg-gray-50 whitespace-nowrap"
              title={tableFull ? "Back to normal size (Esc)" : "Show the table full screen"}
            >
              {tableFull ? (
                <>
                  <Minimize2 size={14} /> Exit full screen
                </>
              ) : (
                <>
                  <Maximize2 size={14} /> Full screen
                </>
              )}
            </button>
          </div>

          <div
            className="overflow-auto"
            style={tableFull ? { flex: 1, minHeight: 0 } : { maxHeight: "calc(100vh - 380px)" }}
          >
            <table className="w-full text-sm whitespace-nowrap border-separate border-spacing-0">
              <thead className="sticky top-0 z-20">
                <tr>
                  <th
                    ref={salesRef}
                    colSpan={9}
                    className={`px-4 py-2 text-left text-xs font-semibold ${st.header} ${st.title}`}
                  >
                    <span className="flex items-center gap-2">
                      <TrendingUp size={14} /> SALES ORDER
                    </span>
                  </th>
                  <th
                    ref={purchaseRef}
                    colSpan={10}
                    style={{ scrollMarginLeft: 220, borderLeft: "4px solid #fdba74" }}
                    className={`px-4 py-2 text-left text-xs font-semibold ${pt.header} ${pt.title}`}
                  >
                    <span className="flex items-center gap-2">
                      <ShoppingCart size={14} /> LINKED PURCHASE
                    </span>
                  </th>
                </tr>
                <tr className="text-left text-[11px] tracking-wide">
                  <th className={`sticky left-0 z-30 px-4 py-3 font-medium ${st.thead}`}>ORDER NO</th>
                  <th className={`px-4 py-3 font-medium ${st.thead}`}>INVOICE NO</th>
                  <th className={`px-4 py-3 font-medium ${st.thead}`}>DEALER</th>
                  <th className={`px-4 py-3 font-medium ${st.thead}`}>SUPPLIER</th>
                  <th className={`px-4 py-3 font-medium ${st.thead}`}>ITEM CODE</th>
                  <th className={`px-4 py-3 font-medium text-right ${st.thead}`}>QTY</th>
                  <th className={`px-4 py-3 font-medium text-right ${st.thead}`}>PRICE</th>
                  <th className={`px-4 py-3 font-medium text-right ${st.thead}`}>DISCOUNT</th>
                  <th className={`px-4 py-3 font-medium text-right ${st.thead}`}>TOTAL</th>

                  <th style={{ borderLeft: "4px solid #fdba74" }} className={`px-4 py-3 font-medium ${pt.thead}`}>
                    INVOICE NO
                  </th>
                  <th className={`px-4 py-3 font-medium ${pt.thead}`}>SUPPLIER</th>
                  <th className={`px-4 py-3 font-medium ${pt.thead}`}>VENDOR CODE</th>
                  <th className={`px-4 py-3 font-medium text-right ${pt.thead}`}>QTY</th>
                  <th className={`px-4 py-3 font-medium text-right ${pt.thead}`}>COST PRICE</th>
                  <th className={`px-4 py-3 font-medium text-right ${pt.thead}`}>OTHER CHARGES</th>
                  <th className={`px-4 py-3 font-medium text-right ${pt.thead}`}>EXCL. GST</th>
                  <th className={`px-4 py-3 font-medium text-right ${pt.thead}`}>INCL. GST</th>
                  <th className={`px-4 py-3 font-medium text-right ${pt.thead}`}>TOTAL AMOUNT</th>
                  <th className={`px-4 py-3 font-medium ${pt.thead}`}>TRANSPORTER</th>
                </tr>
              </thead>

              <tbody>
                {loading && (
                  <tr>
                    <td colSpan={19} className="px-4 py-8 text-center text-gray-400">
                      Loading…
                    </td>
                  </tr>
                )}
                {!loading && error && (
                  <tr>
                    <td colSpan={19} className="px-4 py-8 text-center text-red-600">
                      {error}
                    </td>
                  </tr>
                )}
                {!loading && !error && rows.length === 0 && (
                  <tr>
                    <td colSpan={19} className="px-4 py-8 text-center text-gray-400">
                      No sales orders match these filters.
                    </td>
                  </tr>
                )}

                {!loading &&
                  !error &&
                  rows.map(({ sale: r, purchases }) => {
                    // A sale with 2 linked purchases takes 2 lines; its sales cells span both.
                    const n = Math.max(1, purchases.length);
                    const openSale = () => setSelected({ kind: "sales", record: r });

                    return (
                      <Fragment key={r.id}>
                        {Array.from({ length: n }, (_, i) => {
                          const p = purchases[i];
                          const last = i === n - 1;
                          const openPurchase = () => {
                            if (p) setSelected({ kind: "purchase", record: p });
                          };

                          return (
                            <tr key={i}>
                              {i === 0 && (
                                <>
                                  <td
                                    rowSpan={n}
                                    onClick={openSale}
                                    title="Open this sales order"
                                    className={`${sCell} sticky left-0 z-10`}
                                  >
                                    <p className="font-medium">{r.order_no ?? "—"}</p>
                                    <p className="text-xs text-gray-400">{dateText(r.order_date)}</p>
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={sCell}>
                                    <p className="text-gray-600">{r.invoice_no ?? "—"}</p>
                                    <p className="text-xs text-gray-400">{dateText(r.invoice_date)}</p>
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={sCell}>
                                    <p>{r.dealer_name ?? "—"}</p>
                                    <p className="text-xs text-gray-400">{r.city ?? ""}</p>
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={sCell}>
                                    <p>{r.supplier_name}</p>
                                    <p className="text-xs text-gray-400">
                                      {[r.region, r.branch].filter(Boolean).join(" / ")}
                                    </p>
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={`${sCell} text-gray-600`}>
                                    {r.item_code ?? "—"}
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={`${sCell} text-right`}>
                                    {r.qty ?? "—"}
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={`${sCell} text-right`}>
                                    {money(r.selling_price)}
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={`${sCell} text-right`}>
                                    {money(r.discount)}
                                  </td>
                                  <td rowSpan={n} onClick={openSale} className={`${sCell} text-right font-medium`}>
                                    {money(r.total_amt)}
                                  </td>
                                </>
                              )}

                              {p ? (
                                <>
                                  <td
                                    onClick={openPurchase}
                                    title="Open this purchase"
                                    style={{ borderLeft: "4px solid #fdba74" }}
                                    className={pCell(last)}
                                  >
                                    <p className="font-medium">{p.invoice_no ?? "—"}</p>
                                    <p className="text-xs text-gray-400">{dateText(p.invoice_date)}</p>
                                  </td>
                                  <td onClick={openPurchase} className={pCell(last)}>
                                    <p>{p.supplier_name}</p>
                                    <p className="text-xs text-gray-400">{p.region ?? ""}</p>
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-gray-600`}>
                                    {p.vendor_code ?? "—"}
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-right`}>
                                    {p.qty ?? "—"}
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-right`}>
                                    {money(p.cost_price)}
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-right`}>
                                    {money(p.other_charges)}
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-right`}>
                                    {money(p.total_excl_gst)}
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-right`}>
                                    {money(p.total_incl_gst)}
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-right font-medium`}>
                                    {money(p.total_amount)}
                                  </td>
                                  <td onClick={openPurchase} className={`${pCell(last)} text-gray-600`}>
                                    {p.transporter_name ?? "—"}
                                  </td>
                                </>
                              ) : (
                                <td
                                  colSpan={10}
                                  style={{ borderLeft: "4px solid #fdba74" }}
                                  className="px-4 py-3 bg-white border-b border-gray-300 text-gray-400 italic align-top"
                                >
                                  No purchase is linked to this order yet.
                                </td>
                              )}
                            </tr>
                          );
                        })}
                      </Fragment>
                    );
                  })}
              </tbody>
            </table>
          </div>

          {data && data.total_pages > 1 && (
            <Pager total_pages={data.total_pages} page={page} setPage={setPage} theme={st} />
          )}
        </div>
      </div>

      {selected && (
        <RecordDetailModal
          key={`${selected.kind}-${selected.record.id}`}
          {...selected}
          onClose={() => setSelected(null)}
          onChanged={() => setRefresh((n) => n + 1)}
        />
      )}

      {bulkKind && (
        <BulkUploadModal
          kind={bulkKind}
          onClose={() => setBulkKind(null)}
          onUploaded={() => setRefresh((n) => n + 1)}
        />
      )}
    </DashboardLayout>
  );
}