import { useEffect, useState } from "react";
import { Search } from "lucide-react";
import DashboardLayout from "../../layouts/DashboardLayout";
import StatusBadge from "../../components/StatusBadge";
import PaymentApprovalDrawer from "../../components/PaymentApprovalDrawer";
import { getPaymentInvoices } from "../../api/paymentApprovalApi";
import { PAYMENT_STATUSES } from "../../types/paymentApproval";
import type { PaginatedPaymentInvoices } from "../../types/paymentApproval";

const currency = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

const LIMIT = 10;

const STAT_CARDS = [
  { label: "Approved", color: "text-green-600" },
  { label: "Pending Approval", color: "text-orange-600" },
  { label: "Partially Approved", color: "text-orange-600" },
  { label: "Paid", color: "text-blue-600" },
  { label: "Changed After Approval", color: "text-purple-600" },
];

export default function PaymentApproval() {
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [status, setStatus] = useState("");
  const [page, setPage] = useState(1);

  const [data, setData] = useState<PaginatedPaymentInvoices | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reviewingId, setReviewingId] = useState<number | null>(null);
  const [refreshKey, setRefreshKey] = useState(0);
  const [counts, setCounts] = useState<{ total: number; byStatus: Record<string, number> }>({
    total: 0,
    byStatus: {},
  });

  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search);
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    setPage(1);
  }, [status]);

  useEffect(() => {
    setLoading(true);
    setError(null);
    getPaymentInvoices(
      { status: status || undefined, search: debouncedSearch || undefined },
      page,
      LIMIT
    )
      .then(setData)
      .catch((err) => setError(err instanceof Error ? err.message : "Something went wrong"))
      .finally(() => setLoading(false));
  }, [status, debouncedSearch, page, refreshKey]);

  // Overall counts for the cards (ignore pagination, search and status filter)
  useEffect(() => {
    let cancelled = false;

    Promise.all([
      getPaymentInvoices({}, 1, 1),
      ...PAYMENT_STATUSES.map((s) => getPaymentInvoices({ status: s }, 1, 1)),
    ])
      .then(([all, ...perStatus]) => {
        if (cancelled) return;
        const byStatus: Record<string, number> = {};
        PAYMENT_STATUSES.forEach((s, i) => {
          byStatus[s] = perStatus[i].total;
        });
        setCounts({ total: all.total, byStatus });
      })
      .catch(() => {});

    return () => {
      cancelled = true;
    };
  }, [refreshKey]);

  // Called after Approve / Mark as Paid succeeds, to pull fresh data into this same page/filter.
  const refetch = () => setRefreshKey((k) => k + 1);

  const orders = data?.orders ?? [];

  return (
    <DashboardLayout breadcrumb="Payment Approval">
      <div className="p-6">
        <div className="mb-6">
          <h1 className="text-2xl font-semibold">Payment Approval</h1>
          <p className="text-gray-500 text-sm mt-1">
            {counts.total} invoices. Open any record to verify and approve payment.
          </p>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-4 mb-6">
          <div className="bg-white border border-gray-200 rounded-xl p-5">
            <p className="text-sm text-gray-500">Total Invoices</p>
            <h2 className="text-2xl font-semibold text-black mt-2">{counts.total}</h2>
          </div>

          {STAT_CARDS.map((card) => (
            <div key={card.label} className="bg-white border border-gray-200 rounded-xl p-5">
              <p className="text-sm text-gray-500">{card.label}</p>
              <h2 className={`text-2xl font-semibold mt-2 ${card.color}`}>
                {counts.byStatus[card.label] ?? 0}
              </h2>
            </div>
          ))}
        </div>

        <div className="border border-gray-200 rounded-xl overflow-hidden">
          <div className="flex flex-wrap items-center gap-3 p-4 border-b border-gray-200">
            <div className="relative flex-1 min-w-[200px]">
              <Search size={15} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
              <input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Search invoice or supplier..."
                className="w-full pl-9 pr-3 py-2 text-sm border border-gray-200 rounded-lg"
              />
            </div>

            <select
              value={status}
              onChange={(e) => setStatus(e.target.value)}
              className="text-sm border border-gray-200 rounded-lg px-3 py-2"
            >
              <option value="">Status: All</option>
              {PAYMENT_STATUSES.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </select>

            {data && (
              <span className="text-sm text-gray-400 ml-auto whitespace-nowrap">
                {data.total} record{data.total === 1 ? "" : "s"}
              </span>
            )}
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-[11px] tracking-wide text-gray-400">
                  <th className="px-4 py-3 font-medium">INVOICE</th>
                  <th className="px-4 py-3 font-medium">SUPPLIER</th>
                  <th className="px-4 py-3 font-medium">DATE</th>
                  <th className="px-4 py-3 font-medium text-right">PAYABLE</th>
                  <th className="px-4 py-3 font-medium text-right">MARGIN</th>
                  <th className="px-4 py-3 font-medium">DUE DATE</th>
                  <th className="px-4 py-3 font-medium">STATUS</th>
                  <th className="px-4 py-3 font-medium text-right">ACTION</th>
                </tr>
              </thead>
              <tbody>
                {loading && (
                  <tr>
                    <td colSpan={8} className="px-4 py-8 text-center text-gray-400">
                      Loading…
                    </td>
                  </tr>
                )}
                {!loading && error && (
                  <tr>
                    <td colSpan={8} className="px-4 py-8 text-center text-red-600">
                      {error}
                    </td>
                  </tr>
                )}
                {!loading && !error && orders.length === 0 && (
                  <tr>
                    <td colSpan={8} className="px-4 py-8 text-center text-gray-400">
                      Nothing here right now.
                    </td>
                  </tr>
                )}
                {!loading &&
                  !error &&
                  orders.map((po) => (
                    <tr key={po.id} className="border-t border-gray-100">
                      <td className="px-4 py-3 font-medium">{po.invoice_no}</td>
                      <td className="px-4 py-3">{po.supplier_name}</td>
                      <td className="px-4 py-3 text-gray-600">
                        {po.invoice_date?.slice(0, 10) ?? "—"}
                      </td>
                      <td className="px-4 py-3 text-right">
                        {po.total_payable == null ? "—" : currency.format(po.total_payable)}
                      </td>
                      <td
                        className={`px-4 py-3 text-right font-medium ${
                          po.gross_margin_pct != null && po.gross_margin_pct < 0
                            ? "text-red-600"
                            : "text-gray-900"
                        }`}
                      >
                        {po.gross_margin_pct == null ? "—" : `${po.gross_margin_pct.toFixed(1)}%`}
                      </td>
                      <td className="px-4 py-3 text-gray-600">{po.due_date?.slice(0, 10) ?? "—"}</td>
                      <td className="px-4 py-3">
                        <StatusBadge status={po.status} />
                      </td>
                      <td className="px-4 py-3 text-right">
                        <button
                          onClick={() => setReviewingId(po.id)}
                          className="text-sm px-3 py-1.5 rounded-lg bg-black text-white hover:bg-gray-800"
                        >
                          Review
                        </button>
                      </td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>

          {data && data.total_pages > 1 && (
            <div className="flex items-center justify-between px-4 py-3 border-t border-gray-200 text-sm text-gray-500">
              <span>
                Page {data.page} of {data.total_pages}
              </span>
              <div className="flex gap-2">
                <button
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                  disabled={page <= 1}
                  className="border border-gray-200 rounded-lg px-3 py-1.5 disabled:opacity-40"
                >
                  Prev
                </button>
                <button
                  onClick={() => setPage((p) => Math.min(data.total_pages, p + 1))}
                  disabled={page >= data.total_pages}
                  className="border border-gray-200 rounded-lg px-3 py-1.5 disabled:opacity-40"
                >
                  Next
                </button>
              </div>
            </div>
          )}
        </div>
      </div>

      {reviewingId !== null && (
        <PaymentApprovalDrawer
          invoiceId={reviewingId}
          onClose={() => setReviewingId(null)}
          onActionComplete={refetch}
        />
      )}
    </DashboardLayout>
  );
}