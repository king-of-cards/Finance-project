import { useEffect, useMemo, useState } from "react";
import { X, Check } from "lucide-react";
import {
  getPaymentInvoiceDetail,
  approvePayment,
  markPaymentPaid,
} from "../api/paymentApprovalApi";
import type { PaymentInvoiceDetail, PaymentLine } from "../types/paymentApproval";

const currency = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});
const money = (n: number | null | undefined) => (n == null ? "—" : currency.format(n));
const day = (s: string | null | undefined) => (s ? s.slice(0, 10) : "—");

const STATE_STYLE: Record<string, string> = {
  Complete: "bg-green-50 text-green-700",
  "Partly received": "bg-amber-50 text-amber-700",
  "Not received": "bg-gray-100 text-gray-600",
  Excess: "bg-blue-50 text-blue-700",
};

interface Props {
  invoiceId: number;
  onClose: () => void;
  onActionComplete: () => void;
}

const STEPS = ["Pending Approval", "Approved", "Paid"];

function stepIndex(status: string, paymentStatus: string): number {
  if (status === "Paid") return 2;
  if (status === "Approved" || status === "Partially Approved" || paymentStatus !== "Unpaid") return 1;
  return 0;
}

export default function PaymentApprovalDrawer({ invoiceId, onClose, onActionComplete }: Props) {
  const [detail, setDetail] = useState<PaymentInvoiceDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [ticked, setTicked] = useState<Set<number>>(new Set());
  const [comment, setComment] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

  useEffect(() => {
    setLoading(true);
    setLoadError(null);
    getPaymentInvoiceDetail(invoiceId)
      .then(setDetail)
      .catch((err) => setLoadError(err instanceof Error ? err.message : "Failed to load invoice"))
      .finally(() => setLoading(false));
  }, [invoiceId]);

  const toggle = (id: number) =>
    setTicked((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  // Lines not yet covered by an earlier approval are the ones to tick now.
  const pendingLines = useMemo(
    () => (detail ? detail.line_items.filter((li) => !li.verified) : []),
    [detail]
  );
  const allTicked = pendingLines.every((li) => ticked.has(li.line_item_id));

  const groups = useMemo(() => {
    const m = new Map<string, PaymentLine[]>();
    (detail?.line_items ?? []).forEach((li) => {
      const k = li.order_no ?? "";
      m.set(k, [...(m.get(k) ?? []), li]);
    });
    return Array.from(m.entries());
  }, [detail]);

  const run = async (fn: () => Promise<unknown>, fallback: string) => {
    setSubmitting(true);
    setActionError(null);
    try {
      await fn();
      onActionComplete();
      onClose();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : fallback);
    } finally {
      setSubmitting(false);
    }
  };

  const handleApprove = () =>
    run(() => approvePayment(invoiceId, pendingLines.map((l) => l.line_item_id), comment, dueDate), "Failed to approve payment");
  const handleMarkPaid = () => run(() => markPaymentPaid(invoiceId, comment), "Failed to mark as paid");

  const status = detail?.status ?? "";
  const stepIdx = detail ? stepIndex(detail.status, detail.payment_status) : 0;
  const isPaid = status === "Paid";
  const hasBatches = (detail?.approval_batches ?? 0) > 0;
  const newSinceApproval = hasBatches ? pendingLines.length : 0;
  const unpaidApproved = detail ? detail.approved_total - detail.paid_total : 0;

  return (
    <div className="fixed inset-0 z-50 flex justify-end">
      <div className="absolute inset-0 bg-black/30" onClick={onClose} />
      <div className="relative bg-white h-full w-full max-w-2xl overflow-y-auto p-6">
        <div className="flex justify-between items-start mb-4">
          <div>
            <h2 className="text-lg font-semibold">
              {isPaid ? "Payment Details" : detail?.can_approve ? "Approve Payment" : "Mark as Paid"}
            </h2>
            <p className="text-sm text-gray-500">
              {detail?.invoice_no ?? "…"} · {detail?.supplier_name ?? "…"}
            </p>
          </div>
          <button onClick={onClose} className="text-gray-400 hover:text-gray-600">
            <X size={18} />
          </button>
        </div>

        {loading && <p className="text-sm text-gray-400">Loading…</p>}
        {!loading && loadError && (
          <p className="text-sm text-red-600 bg-red-50 border border-red-200 rounded-lg px-3 py-2">{loadError}</p>
        )}

        {!loading && detail && (
          <>
            {/* Stepper */}
            <div className="flex items-center mb-6 mt-2">
              {STEPS.map((step, i) => {
                const done = i < stepIdx || (isPaid && i === 2);
                const active = i === stepIdx && !done;
                return (
                  <div key={step} className="flex items-center flex-1 last:flex-none">
                    <div className="flex flex-col items-center gap-1">
                      <div
                        className={`w-7 h-7 rounded-full flex items-center justify-center text-xs font-medium ${
                          done ? "bg-black text-white" : active ? "border-2 border-black text-black" : "border border-gray-300 text-gray-400"
                        }`}
                      >
                        {done ? <Check size={13} /> : i + 1}
                      </div>
                      <span className="text-[10px] text-gray-400 whitespace-nowrap">{step}</span>
                    </div>
                    {i < STEPS.length - 1 && <div className={`flex-1 h-px mx-1 mb-4 ${done ? "bg-black" : "bg-gray-200"}`} />}
                  </div>
                );
              })}
            </div>

            {actionError && (
              <p className="text-sm text-red-600 bg-red-50 border border-red-200 rounded-lg px-3 py-2 mb-4">{actionError}</p>
            )}
            {status === "Changed After Approval" && (
              <p className="text-sm text-amber-700 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2 mb-4">
                The approved amount is now higher than the invoice total. Review the purchase data before paying.
              </p>
            )}
            {status === "Partially Approved" && (
              <p className="text-sm text-blue-700 bg-blue-50 border border-blue-200 rounded-lg px-3 py-2 mb-4">
                This invoice grew after an earlier approval. Approving covers the extra{" "}
                {money(detail.outstanding_approval)}
                {newSinceApproval > 0 ? ` and ${newSinceApproval} new line(s)` : ""}.
              </p>
            )}
            {!detail.can_approve && status === "Pending Approval" && (
              <p className="text-sm text-amber-700 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2 mb-4">
                Invoice total is missing. Fix the purchase data before approving.
              </p>
            )}

            {/* Money */}
            <div className="border border-gray-200 rounded-lg p-4 mb-4 text-sm">
              <div className="flex justify-between mb-3">
                <span className="font-medium">Invoice {detail.invoice_no}</span>
                <span className="text-gray-400">{day(detail.invoice_date)}</span>
              </div>
              <div className="flex justify-between text-gray-500 mb-2">
                <span>{detail.line_count} line(s) · {detail.total_qty} units</span>
                <span>{money(detail.base_cost)}</span>
              </div>
              <div className="flex justify-between text-gray-500 mb-2">
                <span>Other charges</span>
                <span>{money(detail.other_charges)}</span>
              </div>
              <div className="flex justify-between text-gray-500 mb-3">
                <span>GST</span>
                <span>{money(detail.gst_amount)}</span>
              </div>
              <div className="flex justify-between font-semibold border-t border-gray-200 pt-3">
                <span>Total Payable</span>
                <span>{money(detail.total_payable)}</span>
              </div>
              {hasBatches && (
                <div className="mt-3 pt-3 border-t border-gray-100 space-y-1 text-gray-500">
                  <div className="flex justify-between"><span>Approved so far ({detail.approval_batches} batch)</span><span>{money(detail.approved_total)}</span></div>
                  <div className="flex justify-between"><span>Paid</span><span>{money(detail.paid_total)}</span></div>
                  <div className="flex justify-between"><span>Approved, waiting to be paid</span><span>{money(unpaidApproved)}</span></div>
                </div>
              )}
              {detail.unreceived_excl != null && Math.abs(detail.unreceived_excl) > 1 && (
                <p className="text-xs text-gray-400 mt-3">
                  {detail.unreceived_excl > 0
                    ? `Invoiced ${money(detail.unreceived_excl)} (ex-GST) more than the lines recorded so far. Recorded for reference.`
                    : `Lines recorded exceed the invoice total by ${money(-detail.unreceived_excl)} (ex-GST). Recorded for reference.`}
                </p>
              )}
            </div>

            {/* Lines grouped by order */}
            <div className="mb-6">
              <p className="text-xs font-semibold text-gray-400 mb-1">PURCHASE LINES — GROUPED BY ORDER</p>
              <p className="text-xs text-gray-400 mb-3">
                {pendingLines.length > 0
                  ? "Tick each line that is new on this invoice. Quantity differences are recorded, not blocked."
                  : "All lines are already covered by an approval."}
              </p>
              <div className="space-y-4">
                {groups.map(([orderNo, lines]) => (
                  <div key={orderNo || "none"}>
                    <p className="text-xs font-medium text-gray-600 mb-1">
                      {orderNo ? `Order ${orderNo} · ${lines[0].dealer_name ?? ""}` : "No linked order (samples / inserts)"}
                    </p>
                    <div className="space-y-2">
                      {lines.map((li) => (
                        <label key={li.line_item_id} className="flex items-start gap-3 border border-gray-200 rounded-lg p-3 cursor-pointer">
                          <input
                            type="checkbox"
                            checked={li.verified || ticked.has(li.line_item_id)}
                            onChange={() => toggle(li.line_item_id)}
                            disabled={li.verified}
                            className="mt-1"
                          />
                          <div className="flex-1 text-sm">
                            <p className="font-medium">
                              {li.item_code ?? li.vendor_code ?? `Line #${li.line_item_id}`}
                              {li.verified && <span className="ml-2 text-[10px] text-green-700 bg-green-50 rounded px-1.5 py-0.5">Approved</span>}
                              {!li.verified && hasBatches && <span className="ml-2 text-[10px] text-blue-700 bg-blue-50 rounded px-1.5 py-0.5">New since approval</span>}
                            </p>
                            <p className="text-xs text-gray-500 mt-0.5">
                              {li.quantity ?? "—"} units on this invoice
                              {li.sale_qty != null ? ` · order line sold ${li.sale_qty}` : ""} · {money(li.total_cost)}
                            </p>
                          </div>
                        </label>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            </div>

            {/* Order context */}
            {detail.order_context.length > 0 && (
              <div className="mb-6">
                <p className="text-xs font-semibold text-gray-400 mb-3">ORDERS THIS INVOICE PAYS FOR</p>
                <div className="space-y-4">
                  {detail.order_context.map((o) => (
                    <div key={o.order_no} className="border border-gray-200 rounded-lg p-4 text-sm">
                      <div className="flex justify-between">
                        <span className="font-medium">Order {o.order_no}</span>
                        <span className="text-gray-400">{day(o.order_date)}</span>
                      </div>
                      <p className="text-xs text-gray-500">{o.dealer_name ?? ""}</p>
                      <div className="grid grid-cols-4 gap-3 mt-3 text-xs">
                        <div><p className="text-gray-400">SALES</p><p className="font-medium text-sm">{money(o.sales_total)}</p></div>
                        <div><p className="text-gray-400">COST (EX-GST)</p><p className="font-medium text-sm">{money(o.cost)}</p></div>
                        <div>
                          <p className="text-gray-400">ORDER MARGIN</p>
                          <p className="font-medium text-sm">{o.margin_pct == null ? "—" : `${o.margin_pct.toFixed(1)}%`}</p>
                        </div>
                        <div>
                          <p className="text-gray-400">INVOICES PAID</p>
                          <p className="font-medium text-sm">{o.invoices_paid} of {o.invoice_count}</p>
                        </div>
                      </div>
                      {o.margin_status !== "OK" && (
                        <p className="text-xs text-gray-400 mt-2">Margin not final: {o.margin_status}.</p>
                      )}

                      <div className="mt-3 space-y-3">
                        {o.items.map((it) => (
                          <div key={it.item} className="border-t border-gray-100 pt-3">
                            <div className="flex items-center justify-between">
                              <span className="font-medium">{it.item || "—"}</span>
                              <span className={`text-[11px] rounded px-2 py-0.5 ${STATE_STYLE[it.state] ?? "bg-gray-100 text-gray-600"}`}>
                                {it.state}
                              </span>
                            </div>
                            <p className="text-xs text-gray-500 mt-1">
                              Sold {it.sold_qty} · received {it.bought_qty}
                              {it.pending_qty > 0 ? ` · ${it.pending_qty} still to come` : ""}
                              {it.state === "Excess" ? ` · ${it.bought_qty - it.sold_qty} over` : ""}
                            </p>
                            <div className="mt-2 space-y-1">
                              {it.deliveries.map((d) => (
                                <div
                                  key={d.purchase_id}
                                  className={`flex justify-between text-xs rounded px-2 py-1 ${d.this_invoice ? "bg-gray-100 font-medium" : "text-gray-500"}`}
                                >
                                  <span>{day(d.invoice_date)} · {d.invoice_no || "no invoice no."}{d.this_invoice ? " (this invoice)" : ""}</span>
                                  <span>{d.qty ?? "—"} units · {d.invoice_status || "—"}</span>
                                </div>
                              ))}
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* This invoice margin */}
            <div className="mb-6">
              <p className="text-xs font-semibold text-gray-400 mb-3">THIS INVOICE ONLY</p>
              <div className="grid grid-cols-2 gap-4 text-sm">
                <div><p className="text-xs text-gray-400">SALE VALUE FOR QTY ON THIS INVOICE</p><p className="font-medium">{money(detail.selling_total)}</p></div>
                <div><p className="text-xs text-gray-400">GROSS PROFIT</p><p className="font-medium">{money(detail.gross_profit)}</p></div>
                <div><p className="text-xs text-gray-400">MARGIN (ON COST)</p><p className="font-medium">{detail.gross_margin_pct == null ? "—" : `${detail.gross_margin_pct.toFixed(1)}%`}</p></div>
              </div>
              {detail.unlinked_lines > 0 && (
                <p className="text-xs text-gray-400 mt-2">Margin hidden: {detail.unlinked_lines} line(s) not linked to a sale.</p>
              )}
            </div>

            {detail.can_approve && (
              <div className="mb-4">
                <label className="text-xs text-gray-400">DUE DATE (OPTIONAL)</label>
                <input type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)}
                  className="mt-1 w-full border border-gray-200 rounded-lg px-3 py-2 text-sm" />
              </div>
            )}
            {(detail.can_approve || detail.can_pay) && (
              <div className="mb-6">
                <label className="text-xs text-gray-400">COMMENT (OPTIONAL)</label>
                <input value={comment} onChange={(e) => setComment(e.target.value)}
                  className="mt-1 w-full border border-gray-200 rounded-lg px-3 py-2 text-sm" />
              </div>
            )}

            {/* Actions */}
            {isPaid ? (
              <div className="text-sm text-gray-500 bg-gray-50 rounded-lg p-3">
                Paid {money(detail.paid_total)} · last payment {day(detail.paid_at)}. Approved by {detail.approved_by ?? "—"}.
              </div>
            ) : (
              <div className="flex justify-end gap-2 border-t border-gray-100 pt-4">
                <button onClick={onClose} className="text-sm px-4 py-2 rounded-lg border border-gray-200">Close</button>
                {detail.can_pay && (
                  <button onClick={handleMarkPaid} disabled={submitting}
                    className="text-sm px-4 py-2 rounded-lg bg-black text-white disabled:opacity-50">
                    {submitting ? "Working…" : `Mark ${money(unpaidApproved)} as Paid`}
                  </button>
                )}
                {detail.can_approve && (
                  <button onClick={handleApprove} disabled={submitting || !allTicked}
                    title={!allTicked ? "Tick every new line before approving" : undefined}
                    className="text-sm px-4 py-2 rounded-lg bg-black text-white disabled:opacity-50">
                    {submitting ? "Working…" : hasBatches ? `Approve extra ${money(detail.outstanding_approval)}` : "Approve Payment"}
                  </button>
                )}
              </div>
            )}
          </>
        )}
      </div>
    </div>
  );
}