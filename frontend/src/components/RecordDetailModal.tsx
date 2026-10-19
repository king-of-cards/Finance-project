import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { AlertTriangle, ShoppingCart, Trash2, TrendingUp, X } from "lucide-react";
import {
  deletePurchaseRecord,
  deleteSalesRecord,
  getPurchaseData,
  getSalesData,
  updatePurchaseRecord,
  updateSalesRecord,
} from "../api/salesPurchaseApi";
import type {
  PurchaseRecord,
  PurchaseUpdate,
  SalesRecord,
  SalesUpdate,
} from "../api/salesPurchaseApi";
import { purchaseCost as costOf, orderSummary, r2n, STATUS_NOTE } from "../utils/margin";

/* ---------------- formatting ---------------- */

// Cost of one purchase = total cost + other charges, excl. GST (same as the Excel export).
function sumCost(list: PurchaseRecord[]): number | null {
  if (list.length === 0) return null;
  let sum = 0;
  for (const p of list) {
    const c = costOf(p);
    if (c == null) return null;
    sum += c;
  }
  return r2n(sum);
}

const currency = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});
const compact = new Intl.NumberFormat("en-IN", { notation: "compact", maximumFractionDigits: 1 });

const money = (v: number | null | undefined) => (v == null ? "—" : currency.format(v));
const pct = (v: number | null | undefined) => (v == null ? "—" : `${v.toFixed(1)}%`);
const dateText = (v: string | null) =>
  v
    ? new Date(v).toLocaleDateString("en-IN", { day: "2-digit", month: "short", year: "numeric" })
    : "—";

/* ---------------- business rules (change here if needed) ---------------- */

// Cost of one purchase = its "Total amount". If that is blank, fall back to
// the incl. GST total, then to total cost.
const purchaseCost = (p: PurchaseRecord) => p.total_amount ?? p.total_incl_gst ?? p.total_cost;

// Sum of cost over linked purchases. null if there are none or any cost is missing.
// function sumCost(list: PurchaseRecord[]): number | null {
//   if (list.length === 0) return null;
//   let sum = 0;
//   for (const p of list) {
//     const c = purchaseCost(p);
//     if (c == null) return null;
//     sum += c;
//   }
//   return sum;
// }

// GST applied = (incl - excl) / excl
function gstOf(p: PurchaseRecord) {
  const ex = p.total_excl_gst;
  const inc = p.total_incl_gst;
  if (ex == null || inc == null) return null;
  const amount = inc - ex;
  return { ex, inc, amount, pct: ex > 0 ? (amount / ex) * 100 : null };
}

/* ---------------- field definitions ---------------- */

type FieldKind = "text" | "int" | "money" | "date";
interface FieldDef {
  key: string;
  label: string;
  kind: FieldKind;
  editable?: boolean;
  required?: boolean;
}

// Not editable: source_sheet (import info) and linked_* (come from the linked sale).
const SALES_FIELDS: FieldDef[] = [
  { key: "order_no", label: "Order no", kind: "text", editable: true },
  { key: "order_date", label: "Order date", kind: "date", editable: true },
  { key: "invoice_no", label: "Invoice no", kind: "text", editable: true },
  { key: "invoice_date", label: "Invoice date", kind: "date", editable: true },
  { key: "dealer_name", label: "Dealer", kind: "text", editable: true },
  { key: "city", label: "City", kind: "text", editable: true },
  { key: "supplier_name", label: "Supplier", kind: "text", editable: true, required: true },
  { key: "region", label: "Region", kind: "text", editable: true },
  { key: "branch", label: "Branch", kind: "text", editable: true },
  { key: "item_code", label: "Item code", kind: "text", editable: true },
  { key: "qty", label: "Qty", kind: "int", editable: true },
  { key: "selling_price", label: "Selling price", kind: "money", editable: true },
  { key: "discount", label: "Discount", kind: "money", editable: true },
  { key: "total_amt", label: "Total amount", kind: "money", editable: true },
  { key: "source_sheet", label: "Source sheet", kind: "text" },
  { key: "remarks", label: "Remarks", kind: "text", editable: true },
];

const PURCHASE_FIELDS: FieldDef[] = [
  { key: "invoice_no", label: "Invoice no", kind: "text", editable: true },
  { key: "invoice_date", label: "Invoice date", kind: "date", editable: true },
  { key: "supplier_name", label: "Supplier", kind: "text", editable: true, required: true },
  { key: "region", label: "Region", kind: "text", editable: true },
  { key: "vendor_code", label: "Vendor code", kind: "text", editable: true },
  { key: "transporter_name", label: "Transporter", kind: "text", editable: true },
  { key: "linked_order_no", label: "Linked order", kind: "text" },
  { key: "linked_dealer_name", label: "Linked dealer", kind: "text" },
  { key: "qty", label: "Qty", kind: "int", editable: true },
  { key: "cost_price", label: "Cost price", kind: "money", editable: true },
  { key: "total_cost", label: "Total cost", kind: "money", editable: true },
  { key: "other_charges", label: "Other charges", kind: "money", editable: true },
  { key: "total_excl_gst", label: "Total excl. GST", kind: "money", editable: true },
  { key: "total_incl_gst", label: "Total incl. GST", kind: "money", editable: true },
  { key: "total_amount", label: "Total amount", kind: "money", editable: true },
  { key: "source_sheet", label: "Source sheet", kind: "text" },
  { key: "remarks", label: "Remarks", kind: "text", editable: true },
];

function showValue(v: unknown, kind: FieldKind): string {
  if (v == null || v === "") return "—";
  if (kind === "money") return money(v as number);
  if (kind === "date") return dateText(v as string);
  return String(v);
}

/* ---------------- draft helpers ---------------- */

type Draft = Record<string, string>;
type Changes = Record<string, string | number | null>;

// Record -> text for the input boxes. Dates become YYYY-MM-DD for <input type="date">.
function toDraft(fields: FieldDef[], rec: Record<string, unknown>): Draft {
  const d: Draft = {};
  for (const f of fields) {
    if (!f.editable) continue;
    const v = rec[f.key];
    d[f.key] = v == null ? "" : f.kind === "date" ? String(v).slice(0, 10) : String(v);
  }
  return d;
}

// Compares the draft with the saved record. Returns only what changed.
// A blank box clears the field (null); blank is refused for required fields.
function buildChanges(
  fields: FieldDef[],
  draft: Draft,
  rec: Record<string, unknown>
): { changes: Changes; error: string | null } {
  const changes: Changes = {};
  for (const f of fields) {
    if (!f.editable) continue;
    const raw = (draft[f.key] ?? "").trim();

    let next: string | number | null;
    if (raw === "") {
      if (f.required) return { changes, error: `${f.label} is required.` };
      next = null;
    } else if (f.kind === "text" || f.kind === "date") {
      next = raw;
    } else {
      const num = Number(raw);
      if (!Number.isFinite(num) || num < 0) return { changes, error: `${f.label} must be a number, 0 or more.` };
      if (f.kind === "int" && !Number.isInteger(num)) return { changes, error: `${f.label} must be a whole number.` };
      next = num;
    }

    const cur = rec[f.key];
    const curNorm = cur == null || cur === "" ? null : f.kind === "date" ? String(cur).slice(0, 10) : cur;
    if (next !== curNorm) changes[f.key] = next;
  }
  return { changes, error: null };
}


/* ---------------- live calculation ---------------- */

const num = (s: string | undefined) => {
  const v = (s ?? "").trim();
  if (v === "") return null;
  const x = Number(v);
  return Number.isFinite(x) ? x : null;
};
const round2 = (x: number) => String(Math.round(x * 100) / 100);

// GST % implied by the SAVED totals, e.g. 18
function savedGstRate(rec: Record<string, unknown>): number | null {
  const ex = rec.total_excl_gst as number | null;
  const inc = rec.total_incl_gst as number | null;
  if (ex == null || inc == null || ex <= 0) return null;
  return Math.round(((inc - ex) / ex) * 10000) / 100;
}

// After one box changes, refill the boxes that depend on it, in order.
// Only fields BELOW the changed one are touched, so typing in a total never
// overwrites the qty or price above it. Edit the formulas here if needed.
function recalc(
  kind: "sales" | "purchase",
  draft: Draft,
  changedKey: string,
  rec: Record<string, unknown>
): { draft: Draft; touched: string[] } {
  const d = { ...draft };
  const touched: string[] = [];

  const set = (key: string, value: number | null) => {
    if (value == null) return; // not enough input yet: leave the box as it is
    d[key] = round2(value);
    touched.push(key);
  };
  const changed = (...keys: string[]) => keys.some((k) => k === changedKey || touched.includes(k));

  if (kind === "sales") {
    if (changed("qty", "selling_price", "discount")) {
      const qty = num(d.qty);
      const price = num(d.selling_price);
      set("total_amt", qty != null && price != null ? qty * price - (num(d.discount) ?? 0) : null);
    }
    return { draft: d, touched };
  }

  if (changed("qty", "cost_price")) {
    const qty = num(d.qty);
    const cp = num(d.cost_price);
    set("total_cost", qty != null && cp != null ? qty * cp : null);
  }
  if (changed("total_cost", "other_charges")) {
    const tc = num(d.total_cost);
    set("total_excl_gst", tc != null ? tc + (num(d.other_charges) ?? 0) : null);
  }
  if (changed("total_excl_gst")) {
    const rate = savedGstRate(rec);
    const ex = num(d.total_excl_gst);
    set("total_incl_gst", rate != null && ex != null ? ex * (1 + rate / 100) : null);
  }
  if (changed("total_incl_gst")) {
    set("total_amount", num(d.total_incl_gst));
  }
  return { draft: d, touched };
}

/* ---------------- one editable card ---------------- */

const TONE = {
  sales: {
    border: "border-emerald-200",
    head: "bg-emerald-50 text-emerald-900",
    btn: "border-emerald-300 text-emerald-800 hover:bg-emerald-50",
  },
  purchase: {
    border: "border-orange-200",
    head: "bg-orange-50 text-orange-900",
    btn: "border-orange-300 text-orange-800 hover:bg-orange-50",
  },
};

const inputCls = "w-full text-sm border border-gray-300 rounded-lg px-2.5 py-1.5";

interface CardProps {
  title: string;
  icon: ReactNode;
  tone: "sales" | "purchase";
  fields: FieldDef[];
  record: object;
  totalKey: string;
  hint?: { label: string; value: number } | null;
  onSave: (changes: Changes) => Promise<void>;
  onDelete: () => Promise<void>;
  children?: ReactNode;
}

function RecordCard({ title, icon, tone, fields, record, totalKey, hint, onSave, onDelete, children }: CardProps) {
  const t = TONE[tone];
  const rec = record as Record<string, unknown>;

  const [draft, setDraft] = useState<Draft>(() => toDraft(fields, rec));
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [auto, setAuto] = useState<string[]>([]);

  // When the saved record changes (after a save), load its values into the boxes.
  // Comparing content, not object identity, so a background reload never wipes what you are typing.
  const signature = JSON.stringify(rec);
  useEffect(() => {
    setDraft(toDraft(fields, rec));
    setErr(null);
    setAuto([]);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signature]);

  const { changes, error: invalid } = buildChanges(fields, draft, rec);
  const dirty = invalid != null || Object.keys(changes).length > 0;

  const totalLabel = fields.find((f) => f.key === totalKey)?.label ?? "Total";
  const totalBlank = (draft[totalKey] ?? "").trim() === "";

  const setField = (key: string, value: string) => {
  const next = recalc(tone, { ...draft, [key]: value }, key, rec);
    setDraft(next.draft);
    setAuto(next.touched); // which boxes were filled automatically
    setSaved(false);
  };

  const save = async () => {
    if (invalid) {
      setErr(invalid);
      return;
    }
    setSaving(true);
    setErr(null);
    try {
      await onSave(changes);
      setSaved(true);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to save");
    } finally {
      setSaving(false);
    }
  };

  const remove = async () => {
    setSaving(true);
    setErr(null);
    try {
      await onDelete(); // on success this card unmounts or the popup closes
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to delete");
      setConfirming(false);
      setSaving(false);
    }
  };

  return (
    <div className={`border rounded-xl overflow-hidden ${t.border}`}>
      <div className={`flex flex-wrap items-center gap-2 px-4 py-2.5 ${t.head}`}>
        {icon}
        <h3 className="text-sm font-semibold">{title}</h3>

        <div className="ml-auto flex flex-wrap items-center gap-2">
          {confirming ? (
            <>
              <span className="text-sm text-red-700">Delete this record?</span>
              <button
                onClick={() => setConfirming(false)}
                disabled={saving}
                className="text-sm border border-gray-300 rounded-lg px-3 py-1 bg-white text-gray-700"
              >
                Cancel
              </button>
              <button
                onClick={remove}
                disabled={saving}
                className="text-sm bg-red-600 text-white rounded-lg px-3 py-1 disabled:opacity-50"
              >
                {saving ? "Deleting…" : "Yes, delete"}
              </button>
            </>
          ) : (
            <>
              {dirty && <span className="text-xs text-amber-700">Unsaved changes</span>}
              {!dirty && saved && <span className="text-xs text-emerald-700">Saved ✓</span>}
              {dirty && (
                <button
                  onClick={() => {
                    setDraft(toDraft(fields, rec));
                    setErr(null);
                    setAuto([]);
                  }}
                  disabled={saving}
                  className={`text-sm border rounded-lg px-3 py-1 bg-white ${t.btn}`}
                >
                  Reset
                </button>
              )}
              <button
                onClick={save}
                disabled={saving || !dirty}
                className="text-sm bg-black text-white rounded-lg px-3 py-1 disabled:opacity-40"
              >
                {saving ? "Saving…" : "Save changes"}
              </button>
              <button
                onClick={() => setConfirming(true)}
                disabled={saving}
                className="flex items-center gap-1 text-sm border border-red-300 text-red-700 rounded-lg px-3 py-1 bg-white hover:bg-red-50"
              >
                <Trash2 size={13} /> Delete
              </button>
            </>
          )}
        </div>
      </div>

      <div className="p-4">
        {rec[totalKey] == null && totalBlank && (
          <div className="mb-4 rounded-lg border border-amber-300 bg-amber-50 p-3 flex flex-wrap items-center gap-2">
            <p className="flex items-center gap-1.5 text-sm font-medium text-amber-900">
              <AlertTriangle size={14} /> {totalLabel} is not filled in. Type it below, then Save changes.
            </p>
            {hint && (
              <button
                onClick={() => setField(totalKey, String(hint.value))}
                className="text-xs underline text-amber-900"
              >
                Fill with {hint.label}: {money(hint.value)}
              </button>
            )}
          </div>
        )}

        {err && <p className="text-sm text-red-600 mb-3">{err}</p>}

        <div className="grid grid-cols-2 md:grid-cols-3 gap-x-6 gap-y-3">
          {fields.map((f) => (
            <div key={f.key} className={f.key === "remarks" ? "col-span-2 md:col-span-3" : ""}>
              <p className="text-[11px] text-gray-400 mb-0.5">
                {f.label}
                {f.required && <span className="text-red-500"> *</span>}
                {auto.includes(f.key) && <span className="text-blue-600"> · auto</span>}
              </p>
              {f.editable ? (
                f.key === "remarks" ? (
                  <textarea
                    rows={2}
                    value={draft[f.key] ?? ""}
                    onChange={(e) => setField(f.key, e.target.value)}
                    className={inputCls}
                  />
                ) : (
                  <input
                        type={f.kind === "text" ? "text" : f.kind === "date" ? "date" : "number"}
                        min={f.kind === "int" || f.kind === "money" ? 0 : undefined}
                        step={f.kind === "money" ? "0.01" : f.kind === "int" ? "1" : undefined}
                        value={draft[f.key] ?? ""}
                        onChange={(e) => setField(f.key, e.target.value)}
                        className={`${inputCls} ${auto.includes(f.key) ? "border-blue-300 bg-blue-50" : ""}`}
                        />
                )
              ) : (
                <p className="text-sm break-words text-gray-600">{showValue(rec[f.key], f.kind)}</p>
              )}
            </div>
          ))}
        </div>

        <p className="text-xs text-gray-400 mt-3">
          Emptying a box clears that field when you save. Fields shown as plain text come from the import or the linked
          order and can't be edited here.
        </p>

        {children}
      </div>
    </div>
  );
}

/* ---------------- small tiles ---------------- */

function Tile({ label, value, tone }: { label: string; value: string; tone?: "good" | "bad" | "plain" }) {
  const color = tone === "good" ? "text-emerald-700" : tone === "bad" ? "text-red-600" : "text-gray-900";
  return (
    <div className="border border-gray-200 rounded-xl px-4 py-3">
      <p className="text-[11px] text-gray-400">{label}</p>
      <p className={`text-lg font-semibold mt-0.5 ${color}`}>{value}</p>
    </div>
  );
}

/* ---------------- profit / loss line graph (plain SVG, no library) ---------------- */

interface Point {
  id: number;
  label: string;
  date: string | null;
  profit: number;
  current: boolean;
}

function ProfitLossChart({ points }: { points: Point[] }) {
  if (points.length < 2) {
    return (
      <p className="text-sm text-gray-500 border border-dashed border-gray-300 rounded-xl p-6 text-center">
        Not enough linked orders with a sales total and purchase total to draw a trend yet.
      </p>
    );
  }

  const W = 760;
  const H = 250;
  const L = 68;
  const R = 16;
  const T = 16;
  const B = 34;
  const vals = points.map((p) => p.profit);
  const min = Math.min(0, ...vals);
  const max = Math.max(0, ...vals);
  const span = max - min || 1;
  const x = (i: number) => L + (i * (W - L - R)) / (points.length - 1);
  const y = (v: number) => T + ((max - v) * (H - T - B)) / span;
  const line = points.map((p, i) => `${i === 0 ? "M" : "L"}${x(i)},${y(p.profit)}`).join(" ");
  const ticks = Array.from(new Set([max, 0, min]));
  const zeroY = y(0);

  return (
    <div>
      <svg viewBox={`0 0 ${W} ${H}`} className="w-full h-auto" role="img" aria-label="Profit and loss by order">
        <rect x={L} y={T} width={W - L - R} height={Math.max(0, zeroY - T)} fill="#f0fdf4" />
        <rect x={L} y={zeroY} width={W - L - R} height={Math.max(0, H - B - zeroY)} fill="#fef2f2" />

        {ticks.map((v) => (
          <g key={v}>
            <line
              x1={L}
              x2={W - R}
              y1={y(v)}
              y2={y(v)}
              stroke={v === 0 ? "#6b7280" : "#e5e7eb"}
              strokeDasharray={v === 0 ? "5 4" : undefined}
            />
            <text x={L - 8} y={y(v) + 4} textAnchor="end" fontSize="11" fill="#6b7280">
              {v < 0 ? "-" : ""}₹{compact.format(Math.abs(v))}
            </text>
          </g>
        ))}

        {max > 0 && (
          <text x={L + 6} y={T + 12} fontSize="11" fill="#15803d">
            Profit
          </text>
        )}
        {min < 0 && (
          <text x={L + 6} y={H - B - 6} fontSize="11" fill="#b91c1c">
            Loss
          </text>
        )}

        <path d={line} fill="none" stroke="#374151" strokeWidth="2" strokeLinejoin="round" />

        {points.map((p, i) => (
          <circle
            key={p.id}
            cx={x(i)}
            cy={y(p.profit)}
            r={p.current ? 6.5 : 3.5}
            fill={p.profit >= 0 ? "#16a34a" : "#dc2626"}
            stroke={p.current ? "#111827" : "none"}
            strokeWidth={p.current ? 2.5 : 0}
          >
            <title>
              {p.label}
              {p.current ? " (this order)" : ""} — {dateText(p.date)} — {p.profit >= 0 ? "Profit" : "Loss"}{" "}
              {money(Math.abs(p.profit))}
            </title>
          </circle>
        ))}

        <text x={L} y={H - 10} fontSize="11" fill="#6b7280">
          {dateText(points[0].date)}
        </text>
        <text x={W - R} y={H - 10} fontSize="11" fill="#6b7280" textAnchor="end">
          {dateText(points[points.length - 1].date)}
        </text>
      </svg>

      <div className="flex flex-wrap gap-4 text-xs text-gray-500 mt-2">
        <span className="flex items-center gap-1.5">
          <span className="w-2.5 h-2.5 rounded-full bg-green-600" /> Profit
        </span>
        <span className="flex items-center gap-1.5">
          <span className="w-2.5 h-2.5 rounded-full bg-red-600" /> Loss
        </span>
        <span className="flex items-center gap-1.5">
          <span className="w-3.5 h-3.5 rounded-full border-2 border-gray-900" /> This order
        </span>
        <span className="text-gray-400">Hover a point to see the order and amount.</span>
      </div>
    </div>
  );
}

/* ---------------- the popup ---------------- */

type Props =
  | { kind: "sales"; record: SalesRecord; onClose: () => void; onChanged: () => void }
  | { kind: "purchase"; record: PurchaseRecord; onClose: () => void; onChanged: () => void };

export default function RecordDetailModal(props: Props) {
  const { kind, onClose, onChanged } = props;

  // The row that was clicked. Kept in state so edits show up straight away.
  const [base, setBase] = useState<SalesRecord | PurchaseRecord>(props.record);
  const [sale, setSale] = useState<SalesRecord | null>(null);
  const [purchases, setPurchases] = useState<PurchaseRecord[]>([]);
  const [orderLines, setOrderLines] = useState<{ sale: SalesRecord; purchases: PurchaseRecord[] }[]>([]);
  const [points, setPoints] = useState<Point[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [version, setVersion] = useState(0);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  useEffect(() => {
    let cancelled = false;

    (async () => {
      if (version === 0) setLoading(true);
      setError(null);
      try {
        // 1. Find the sale and all purchases linked to it
        let saleRec: SalesRecord | null = null;
        let linked: PurchaseRecord[] = [];

        if (kind === "sales") {
          saleRec = base as SalesRecord;
          linked = (await getPurchaseData({ sales_id: saleRec.id, limit: 100 })).records;
        } else {
          const p = base as PurchaseRecord;
          if (p.sales_id != null) {
            const [found, list] = await Promise.all([
              p.linked_order_no
                ? getSalesData({ search: p.linked_order_no, limit: 50 })
                : Promise.resolve(null),
              getPurchaseData({ sales_id: p.sales_id, limit: 100 }),
            ]);
            saleRec = found?.records.find((s) => s.id === p.sales_id) ?? null;
            linked = list.records;
          } else {
            linked = [p];
          }
        }

                // 1b. Every sales line of the same order (Excel works out margin per whole order)
        let lines: { sale: SalesRecord; purchases: PurchaseRecord[] }[] = [];
        if (saleRec) {
          const s0 = saleRec;
          if (s0.order_no == null) {
            lines = [{ sale: s0, purchases: linked }];
          } else {
            const res = await getSalesData({ supplier: s0.supplier_name, search: s0.order_no, limit: 100 });
            const same = res.records.filter(
              (s) => s.order_no === s0.order_no && s.supplier_name === s0.supplier_name && s.id !== s0.id
            );
            const others = await Promise.all(
              same.map(async (s) => ({
                sale: s,
                purchases: (await getPurchaseData({ sales_id: s.id, limit: 100 })).records,
              }))
            );
            lines = [{ sale: s0, purchases: linked }, ...others];
          }
        }

        // 2. History for the graph: profit of each recent order of this supplier
        let history: Point[] = [];
        if (saleRec) {
          const supplier = saleRec.supplier_name;
          const [allSales, allPurchases] = await Promise.all([
            getSalesData({ supplier, limit: 100 }),
            getPurchaseData({ supplier, limit: 100 }),
          ]);

          const salesById = new Map<number, SalesRecord>(allSales.records.map((s) => [s.id, s]));
          salesById.set(saleRec.id, saleRec);

          const purchasesBySale = new Map<number, PurchaseRecord[]>();
          allPurchases.records.forEach((p) => {
            if (p.sales_id == null) return;
            purchasesBySale.set(p.sales_id, [...(purchasesBySale.get(p.sales_id) ?? []), p]);
          });
          purchasesBySale.set(saleRec.id, linked); // exact list for the open order

          salesById.forEach((s, id) => {
            const cost = sumCost(purchasesBySale.get(id) ?? []);
            if (s.total_amt == null || cost == null) return;
            history.push({
              id,
              label: s.order_no ?? `Order #${id}`,
              date: s.order_date,
              profit: s.total_amt - cost,
              current: id === saleRec!.id,
            });
          });
          history = history.sort((a, b) => (a.date ?? "9999").localeCompare(b.date ?? "9999"));
        }

        if (cancelled) return;
        setSale(saleRec);
        setOrderLines(lines);
        setPurchases(linked);
        setPoints(history);
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : "Something went wrong");
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version]);

  /* ----- save ----- */

  const saveSale = async (changes: Changes) => {
    if (!sale) return;
    const updated = await updateSalesRecord(sale, changes as SalesUpdate);
    const merged = { ...sale, ...updated };
    if (kind === "sales") setBase(merged);
    setSale(merged);
    setVersion((v) => v + 1);
    onChanged();
  };

  const savePurchase = (id: number) => async (changes: Changes) => {
    const current = purchases.find((p) => p.id === id);
    if (!current) return;
    const updated = await updatePurchaseRecord(current, changes as PurchaseUpdate);
    if (kind === "purchase" && base.id === id) setBase({ ...(base as PurchaseRecord), ...updated });
    setPurchases((list) => list.map((p) => (p.id === id ? { ...p, ...updated } : p)));
    setVersion((v) => v + 1);
    onChanged();
  };

  /* ----- delete ----- */

  const removeSale = async () => {
    if (!sale) return;
    await deleteSalesRecord(sale.id); // throws (409) if purchases are still linked
    onChanged();
    onClose();
  };

  const removePurchase = (id: number) => async () => {
    await deletePurchaseRecord(id);
    onChanged();
    if (kind === "purchase" && base.id === id) {
      onClose(); // the row you opened is gone
      return;
    }
    setPurchases((list) => list.filter((p) => p.id !== id));
    setVersion((v) => v + 1);
  };

  const summary = sale ? orderSummary(sale.order_no, orderLines.length ? orderLines : [{ sale, purchases }]) : null;
  const revenue = summary ? summary.sales : null;
  const cost = summary && summary.purchaseCount > 0 ? summary.cost : null;
  const profit = summary ? summary.profit : null;
  const margin = summary ? summary.margin : null;

  const orderedPurchases =
    kind === "purchase"
      ? [...purchases].sort((a, b) => Number(b.id === base.id) - Number(a.id === base.id))
      : purchases;

  const title =
    kind === "sales"
      ? `Order ${(base as SalesRecord).order_no ?? `#${base.id}`}`
      : `Invoice ${(base as PurchaseRecord).invoice_no ?? `#${base.id}`}`;

  let note: string | null = null;
  if (!loading) {
    if (!sale) note = "This purchase is not linked to a sales order, so profit or loss can't be worked out.";
    else if (revenue == null) note = "The sales total is not filled in. Fill it in the Sales card below to see profit or loss.";
    else if (purchases.length === 0) note = "No purchase is linked to this order yet, so there is no cost to compare against.";
    else if (cost == null) note = "A linked purchase has no total amount. Fill it in below to see profit or loss.";
  }

  return (
    // Clicking outside no longer closes the popup, so unsaved edits are not lost by accident.
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 p-4">
      <div className="w-full max-w-5xl bg-white rounded-xl shadow-xl my-6">
        <div className="flex items-center gap-3 px-6 py-4 border-b border-gray-200">
          <span
            className={`text-xs font-medium px-2.5 py-1 rounded-full ${
              kind === "sales" ? "bg-emerald-100 text-emerald-800" : "bg-orange-100 text-orange-800"
            }`}
          >
            {kind === "sales" ? "Sales" : "Purchase"}
          </span>
          <h2 className="text-lg font-semibold">{title}</h2>
          <button onClick={onClose} className="ml-auto text-gray-400 hover:text-gray-700" title="Close">
            <X size={18} />
          </button>
        </div>

        <div className="p-6 space-y-6">
          {loading && <p className="text-sm text-gray-400 text-center py-10">Loading…</p>}
          {!loading && error && <p className="text-sm text-red-600 text-center py-10">{error}</p>}

          {!loading && !error && (
            <>
              <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
                <Tile label="Order sales total" value={money(revenue)} />
                <Tile label="Order purchase cost (excl. GST)" value={money(cost)} />
                <Tile
                  label={profit == null ? "Profit / Loss" : profit >= 0 ? "Profit" : "Loss"}
                  value={profit == null ? "—" : money(Math.abs(profit))}
                  tone={profit == null ? "plain" : profit >= 0 ? "good" : "bad"}
                />
                <Tile
                  label="Margin (profit ÷ cost)"
                  value={pct(margin)}
                  tone={margin == null ? "plain" : margin >= 0 ? "good" : "bad"}
                />
              </div>
              {note && (
                <p className="flex items-start gap-2 text-sm text-amber-900 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2">
                  <AlertTriangle size={15} className="mt-0.5 shrink-0" /> {note}
                </p>
              )}

              <section>
                <h3 className="text-sm font-semibold mb-1">Profit and loss by order</h3>
                <p className="text-xs text-gray-500 mb-3">
                  {sale
                    ? `Each point is one ${sale.supplier_name} order: sales total minus linked purchase cost, oldest to newest (latest 100 orders).`
                    : "Link this purchase to a sales order to see the trend."}
                </p>
                {sale && <ProfitLossChart points={points} />}
              </section>

              {sale && (
                <RecordCard
                  title={`Sales data: order ${sale.order_no ?? `#${sale.id}`}`}
                  icon={<TrendingUp size={16} />}
                  tone="sales"
                  fields={SALES_FIELDS}
                  record={sale}
                  totalKey="total_amt"
                  hint={
                    sale.qty != null && sale.selling_price != null
                      ? { label: "qty × price", value: sale.qty * sale.selling_price }
                      : null
                  }
                  onSave={saveSale}
                  onDelete={removeSale}
                />
              )}

              {orderedPurchases.map((p) => {
                const g = gstOf(p);
                return (
                  <RecordCard
                    key={p.id}
                    title={`Purchase data: invoice ${p.invoice_no ?? `#${p.id}`}`}
                    icon={<ShoppingCart size={16} />}
                    tone="purchase"
                    fields={PURCHASE_FIELDS}
                    record={p}
                    totalKey="total_amount"
                    hint={
                      p.total_incl_gst != null ? { label: "the incl. GST total", value: p.total_incl_gst } : null
                    }
                    onSave={savePurchase(p.id)}
                    onDelete={removePurchase(p.id)}
                  >
                    <div className="mt-5">
                      <p className="text-xs font-medium text-gray-500 mb-2">GST on this purchase (saved values)</p>
                      <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
                        <Tile label="Excl. GST" value={money(g?.ex)} />
                        <Tile label="Incl. GST" value={money(g?.inc)} />
                        <Tile label="GST amount" value={money(g?.amount)} />
                        <Tile label="GST applied" value={pct(g?.pct)} tone="plain" />
                      </div>
                      {!g && (
                        <p className="text-xs text-gray-500 mt-2">
                          GST % can't be worked out until both the excl. and incl. GST totals are filled in and saved.
                        </p>
                      )}
                    </div>
                  </RecordCard>
                );
              })}

              {sale && (
                <p className="text-xs text-gray-400">
                  Sales records have no GST columns in the database, so GST is shown from the linked purchase.
                </p>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}