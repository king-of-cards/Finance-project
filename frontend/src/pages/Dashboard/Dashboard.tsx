import { useEffect, useState } from "react";
import { Download } from "lucide-react";
import DashboardLayout from "../../layouts/DashboardLayout";
import StatCard from "../../components/StatCard";
import SimpleBarChart from "../../components/SimpleBarChart";
import { getDashboardOverview } from "../../api/dashboardApi";
import { exportReport } from "../../api/reportsApi";
import { getVendors } from "../../api/vendorApi";
import type { DashboardOverview } from "../../types/dashboard";
import type { Vendor } from "../../types/vendor";

const currency = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  minimumFractionDigits: 0,
  maximumFractionDigits: 0,
});
const count = new Intl.NumberFormat("en-IN");

const fmtCurrency = (v: number) => currency.format(v);
const fmtPct = (v: number) => `${v.toFixed(1)}%`;
const money = (v: number | null) => (v == null ? "—" : currency.format(v));
const num = (v: number | null) => (v == null ? "—" : count.format(v));
const text = (v: string | null) => (v && v.trim() !== "" ? v : "—");
const date = (v: string | null) => {
  if (!v) return "—";
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? "—" : d.toLocaleDateString("en-IN");
};

export default function Dashboard() {
  const [vendors, setVendors] = useState<Vendor[]>([]);
  const [vendorId, setVendorId] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [appliedFilters, setAppliedFilters] = useState({ vendorId: "", from: "", to: "" });

  const [data, setData] = useState<DashboardOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [exporting, setExporting] = useState(false);

  useEffect(() => {
    getVendors().then(setVendors).catch(() => setVendors([]));
  }, []);

  useEffect(() => {
    setLoading(true);
    setError(null);
    getDashboardOverview(appliedFilters)
      .then(setData)
      .catch((err) => setError(err instanceof Error ? err.message : "Failed to load dashboard"))
      .finally(() => setLoading(false));
  }, [appliedFilters]);

  const applyFilters = () => setAppliedFilters({ vendorId, from, to });
  const resetFilters = () => {
    setVendorId("");
    setFrom("");
    setTo("");
    setAppliedFilters({ vendorId: "", from: "", to: "" });
  };

  const handleExport = async () => {
    setExporting(true);
    try {
      await exportReport("monthly", "csv", appliedFilters);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to export");
    } finally {
      setExporting(false);
    }
  };

  const k = data?.kpis;
  const dash = "—";
  const stats = [
    { label: "Total Sales", value: k ? currency.format(k.total_sales) : dash },
    { label: "Total Orders", value: k ? count.format(k.total_orders) : dash },
    { label: "Total Purchase Cost", value: k ? currency.format(k.total_spend) : dash },
    { label: "Gross Profit", value: k ? currency.format(k.gross_margin) : dash },
    { label: "Margin (profit / cost)", value: k ? fmtPct(k.avg_margin_pct) : dash },
    { label: "Active Vendors", value: k ? count.format(k.active_vendors) : dash },
    { label: "GST Paid", value: k ? currency.format(k.total_gst) : dash },
    { label: "Other Charges", value: k ? currency.format(k.total_other_charges) : dash },
    { label: "Qty Sold", value: k ? count.format(k.total_qty_sold) : dash },
    { label: "Qty Purchased", value: k ? count.format(k.total_qty_purchased) : dash },
    { label: "Orders in Margin", value: k ? count.format(k.margin_orders_counted) : dash },
    { label: "Unlinked Sales Rows", value: k ? count.format(k.unlinked_sales_rows) : dash },
  ];

  return (
    <DashboardLayout breadcrumb="Dashboard">
      <div className="p-6">
        <div className="flex justify-between items-start mb-6">
          <div>
            <h1 className="text-2xl font-semibold">Procurement Overview</h1>
            <p className="text-gray-500 text-sm mt-1">Sales, purchase cost and margins across suppliers.</p>
          </div>
          <button
            onClick={handleExport}
            disabled={exporting}
            className="flex items-center gap-2 border border-gray-200 rounded-lg px-4 py-2 text-sm hover:bg-gray-50 disabled:opacity-50"
          >
            <Download size={14} /> {exporting ? "Exporting…" : "Export Report"}
          </button>
        </div>

        <div className="flex flex-wrap items-end gap-3 mb-6 border border-gray-200 rounded-xl p-4">
          <div>
            <label className="text-xs text-gray-400">SUPPLIER</label>
            <select
              value={vendorId}
              onChange={(e) => setVendorId(e.target.value)}
              className="mt-1 block text-sm border border-gray-200 rounded-lg px-3 py-2"
            >
              <option value="">All suppliers</option>
              {vendors.map((v) => (
                <option key={v.vendor_id} value={v.vendor_id}>
                  {v.name}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="text-xs text-gray-400">FROM</label>
            <input
              type="date"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
              className="mt-1 block text-sm border border-gray-200 rounded-lg px-3 py-2"
            />
          </div>
          <div>
            <label className="text-xs text-gray-400">TO</label>
            <input
              type="date"
              value={to}
              onChange={(e) => setTo(e.target.value)}
              className="mt-1 block text-sm border border-gray-200 rounded-lg px-3 py-2"
            />
          </div>
          <button onClick={applyFilters} className="text-sm bg-black text-white rounded-lg px-4 py-2">
            Apply
          </button>
          <button onClick={resetFilters} className="text-sm border border-gray-200 rounded-lg px-4 py-2">
            Reset
          </button>
        </div>

        {error && (
          <p className="text-sm text-red-600 bg-red-50 border border-red-200 rounded-lg px-3 py-2 mb-4">{error}</p>
        )}
        {loading && <p className="text-sm text-gray-400 mb-4">Loading…</p>}

        <div className="grid grid-cols-4 gap-4 mb-2">
          {stats.map((s) => (
            <StatCard key={s.label} {...s} />
          ))}
        </div>
        {k && k.margin_orders_excluded > 0 && (
          <p className="text-xs text-gray-500 mb-6">
            Margin only counts orders where every item has a linked purchase with a cost and matching quantity.{" "}
            {count.format(k.margin_orders_excluded)} order(s) are excluded.
          </p>
        )}
        {!(k && k.margin_orders_excluded > 0) && <div className="mb-6" />}

        {data && (
          <>
            <div className="grid grid-cols-2 gap-4 mb-6">
              <SimpleBarChart title="Sales by Month" points={data.sales_by_month ?? []} formatValue={fmtCurrency} />
              <SimpleBarChart
                title="Purchases by Month"
                points={data.monthly_value ?? []}
                formatValue={fmtCurrency}
              />
              <SimpleBarChart
                title="Landing Cost Trend (cost + other charges)"
                points={data.landing_cost_trend ?? []}
                formatValue={fmtCurrency}
              />
              <SimpleBarChart title="Margin % by Month" points={data.margin_trend ?? []} formatValue={fmtPct} />
              <SimpleBarChart
                title="Top Suppliers by Purchase Spend"
                points={data.vendor_wise_spend ?? []}
                formatValue={fmtCurrency}
              />
              <SimpleBarChart title="Margin % by Supplier" points={data.margin_by_vendor ?? []} formatValue={fmtPct} />
              <SimpleBarChart
                title="Other Charges by Month"
                points={data.transport_trend ?? []}
                formatValue={fmtCurrency}
              />
            </div>

            <div className="grid grid-cols-1 gap-6">
              <div className="border border-gray-200 rounded-xl overflow-hidden">
                <p className="text-sm font-semibold px-4 py-3 border-b border-gray-200">Recent Sales</p>
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left text-[11px] tracking-wide text-gray-400">
                      <th className="px-4 py-3 font-medium">ORDER NO</th>
                      <th className="px-4 py-3 font-medium">DATE</th>
                      <th className="px-4 py-3 font-medium">SUPPLIER</th>
                      <th className="px-4 py-3 font-medium">DEALER</th>
                      <th className="px-4 py-3 font-medium">CITY</th>
                      <th className="px-4 py-3 font-medium">INVOICE</th>
                      <th className="px-4 py-3 font-medium text-right">QTY</th>
                      <th className="px-4 py-3 font-medium text-right">AMOUNT</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(data.recent_sales ?? []).length === 0 && (
                      <tr>
                        <td colSpan={8} className="px-4 py-6 text-center text-gray-400">
                          No recent sales.
                        </td>
                      </tr>
                    )}
                    {(data.recent_sales ?? []).map((s) => (
                      <tr key={s.id} className="border-t border-gray-100">
                        <td className="px-4 py-3 font-medium">{text(s.order_no)}</td>
                        <td className="px-4 py-3">{date(s.order_date)}</td>
                        <td className="px-4 py-3">{s.supplier_name}</td>
                        <td className="px-4 py-3">{text(s.dealer_name)}</td>
                        <td className="px-4 py-3">{text(s.city)}</td>
                        <td className="px-4 py-3">{text(s.invoice_no)}</td>
                        <td className="px-4 py-3 text-right">{num(s.qty)}</td>
                        <td className="px-4 py-3 text-right">{money(s.total_amt)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              <div className="border border-gray-200 rounded-xl overflow-hidden">
                <p className="text-sm font-semibold px-4 py-3 border-b border-gray-200">Recent Purchases</p>
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left text-[11px] tracking-wide text-gray-400">
                      <th className="px-4 py-3 font-medium">INVOICE NO</th>
                      <th className="px-4 py-3 font-medium">DATE</th>
                      <th className="px-4 py-3 font-medium">SUPPLIER</th>
                      <th className="px-4 py-3 font-medium">VENDOR CODE</th>
                      <th className="px-4 py-3 font-medium">TRANSPORTER</th>
                      <th className="px-4 py-3 font-medium text-right">QTY</th>
                      <th className="px-4 py-3 font-medium text-right">COST</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(data.recent_purchases ?? []).length === 0 && (
                      <tr>
                        <td colSpan={7} className="px-4 py-6 text-center text-gray-400">
                          No recent purchases.
                        </td>
                      </tr>
                    )}
                    {(data.recent_purchases ?? []).map((p) => (
                      <tr key={p.id} className="border-t border-gray-100">
                        <td className="px-4 py-3 font-medium">{text(p.invoice_no)}</td>
                        <td className="px-4 py-3">{date(p.invoice_date)}</td>
                        <td className="px-4 py-3">{p.supplier_name}</td>
                        <td className="px-4 py-3">{text(p.vendor_code)}</td>
                        <td className="px-4 py-3">{text(p.transporter_name)}</td>
                        <td className="px-4 py-3 text-right">{num(p.qty)}</td>
                        <td className="px-4 py-3 text-right">{money(p.total_cost)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </>
        )}
      </div>
    </DashboardLayout>
  );
}