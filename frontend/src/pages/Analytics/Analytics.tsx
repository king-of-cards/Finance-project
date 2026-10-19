import { useEffect, useState, type ReactNode } from "react";
import DashboardLayout from "../../layouts/DashboardLayout";
import StatCard from "../../components/StatCard";
import SimpleBarChart from "../../components/SimpleBarChart";
import { getAnalyticsOverview } from "../../api/analyticsApi";
import type { AnalyticsOverview } from "../../types/analytics";
import type { ChartPoint } from "../../types/dashboard";

const currency = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  minimumFractionDigits: 0,
  maximumFractionDigits: 0,
});
const currency2 = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});
const count = new Intl.NumberFormat("en-IN");

const fmtCurrency = (v: number) => currency.format(v);
const fmtCount = (v: number) => count.format(v);
const fmtPct = (v: number) => `${v.toFixed(1)}%`;

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="mb-8">
      <h2 className="text-lg font-semibold mb-3">{title}</h2>
      {children}
    </section>
  );
}

function pickExtreme(points: ChartPoint[], mode: "max" | "min"): ChartPoint | null {
  if (!points.length) return null;
  return points.reduce((a, b) => (mode === "max" ? (b.value > a.value ? b : a) : b.value < a.value ? b : a));
}

export default function Analytics() {
  const [data, setData] = useState<AnalyticsOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Optional filters (backend: AnalyticsFilters From / To / Supplier).
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [supplier, setSupplier] = useState("");

  useEffect(() => {
    setLoading(true);
    setError(null);
    getAnalyticsOverview({ from, to, supplier } as Parameters<typeof getAnalyticsOverview>[0])
      .then(setData)
      .catch((err) => setError(err instanceof Error ? err.message : "Failed to load analytics"))
      .finally(() => setLoading(false));
  }, [from, to, supplier]);

  const k = data?.kpis;
  const marginSuppliers = data?.margin_by_supplier ?? [];
  const highestMargin = pickExtreme(marginSuppliers, "max");
  const lowestMargin = pickExtreme(marginSuppliers, "min");

  const dash = "—";

  const salesStats = [
    { label: "Total Sales", value: k ? currency.format(k.total_sales_amount) : dash },
    { label: "Orders", value: k ? fmtCount(k.total_orders) : dash },
    { label: "Invoices", value: k ? fmtCount(k.total_invoices) : dash },
    { label: "Qty Sold", value: k ? fmtCount(k.total_qty_sold) : dash },
    { label: "Avg Selling Price / unit", value: k ? currency2.format(k.avg_selling_price) : dash },
    { label: "Avg Discount", value: k ? fmtPct(k.avg_discount * 100) : dash },
    { label: "Dealers", value: k ? fmtCount(k.unique_dealers) : dash },
    { label: "Cities", value: k ? fmtCount(k.unique_cities) : dash },
  ];

  const purchaseStats = [
    { label: "Purchase Cost", value: k ? currency.format(k.total_cost) : dash },
    { label: "Other Charges", value: k ? currency.format(k.total_other_charges) : dash },
    { label: "GST Paid", value: k ? currency.format(k.total_gst) : dash },
    { label: "Total incl. GST", value: k ? currency.format(k.total_incl_gst) : dash },
    { label: "Qty Purchased", value: k ? fmtCount(k.total_qty_purchased) : dash },
    { label: "Avg Cost Price / unit", value: k ? currency2.format(k.avg_cost_price) : dash },
    { label: "Purchase Invoices", value: k ? fmtCount(k.total_purchase_rows) : dash },
    { label: "Transporters", value: k ? fmtCount(k.unique_transporters) : dash },
  ];

  const marginStats = [
    { label: "Gross Profit", value: k ? currency.format(k.gross_margin) : dash },
    { label: "Margin (profit / cost)", value: k ? fmtPct(k.gross_margin_pct) : dash },
    { label: "Highest Margin Supplier", value: highestMargin?.label ?? dash },
    { label: "Lowest Margin Supplier", value: lowestMargin?.label ?? dash },
    { label: "Orders in Margin", value: k ? fmtCount(k.margin_orders_counted) : dash },
    { label: "Orders Excluded", value: k ? fmtCount(k.margin_orders_excluded) : dash },
    { label: "Unlinked Sales Rows", value: k ? fmtCount(k.unlinked_sales_rows) : dash },
  ];

  return (
    <DashboardLayout breadcrumb="Analytics">
      <div className="p-6">
        <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold">Analytics</h1>
            <p className="text-gray-500 text-sm mt-1">Sales, purchases and margin across suppliers and time.</p>
          </div>
          <div className="flex flex-wrap items-end gap-3 text-sm">
            <label className="flex flex-col gap-1">
              <span className="text-gray-500">From</span>
              <input
                type="date"
                value={from}
                onChange={(e) => setFrom(e.target.value)}
                className="border border-gray-300 rounded-lg px-2 py-1"
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="text-gray-500">To</span>
              <input
                type="date"
                value={to}
                onChange={(e) => setTo(e.target.value)}
                className="border border-gray-300 rounded-lg px-2 py-1"
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="text-gray-500">Supplier</span>
              <input
                type="text"
                value={supplier}
                placeholder="Exact name"
                onChange={(e) => setSupplier(e.target.value)}
                className="border border-gray-300 rounded-lg px-2 py-1"
              />
            </label>
            {(from || to || supplier) && (
              <button
                type="button"
                onClick={() => {
                  setFrom("");
                  setTo("");
                  setSupplier("");
                }}
                className="border border-gray-300 rounded-lg px-3 py-1 hover:bg-gray-50"
              >
                Clear
              </button>
            )}
          </div>
        </div>

        {error && (
          <p className="text-sm text-red-600 bg-red-50 border border-red-200 rounded-lg px-3 py-2 mb-4">{error}</p>
        )}
        {loading && <p className="text-sm text-gray-400 mb-4">Loading…</p>}

        <Section title="Sales">
          <div className="grid grid-cols-4 gap-4">
            {salesStats.map((s) => (
              <StatCard key={s.label} {...s} />
            ))}
          </div>
        </Section>

        <Section title="Purchases">
          <div className="grid grid-cols-4 gap-4">
            {purchaseStats.map((s) => (
              <StatCard key={s.label} {...s} />
            ))}
          </div>
        </Section>

        <Section title="Margin">
          <div className="grid grid-cols-4 gap-4">
            {marginStats.map((s) => (
              <StatCard key={s.label} {...s} />
            ))}
          </div>
          {k && k.margin_orders_excluded > 0 && (
            <p className="text-xs text-gray-500 mt-2">
              Margin only counts orders where every item has a linked purchase with a cost and matching quantity.{" "}
              {fmtCount(k.margin_orders_excluded)} order(s) are excluded.
            </p>
          )}
        </Section>

        {data && (
          <>
            <Section title="Sales Trends">
              <div className="grid grid-cols-2 gap-4">
                <SimpleBarChart title="Sales by Month" points={data.sales_by_month ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart title="Qty Sold by Month" points={data.qty_sold_by_month ?? []} formatValue={fmtCount} />
                <SimpleBarChart title="Sales by Supplier" points={data.sales_by_supplier ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart title="Sales by Region" points={data.sales_by_region ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart title="Top 10 Dealers" points={data.top_dealers ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart title="Top 10 Cities" points={data.top_cities ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart title="Top 10 Items (units sold)" points={data.top_items ?? []} formatValue={fmtCount} />
              </div>
            </Section>

            <Section title="Purchase Trends">
              <div className="grid grid-cols-2 gap-4">
                <SimpleBarChart title="Purchases by Month" points={data.purchase_by_month ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart title="GST by Month" points={data.gst_by_month ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart title="Purchases by Supplier" points={data.purchase_by_supplier ?? []} formatValue={fmtCurrency} />
                <SimpleBarChart
                  title="Purchases by Transporter"
                  points={data.purchase_by_transporter ?? []}
                  formatValue={fmtCurrency}
                />
                <SimpleBarChart title="Cost Breakdown" points={data.cost_breakdown ?? []} formatValue={fmtCurrency} />
              </div>
            </Section>

            <Section title="Margin by Supplier">
              <div className="grid grid-cols-2 gap-4">
                <SimpleBarChart title="Margin % by Supplier" points={marginSuppliers} formatValue={fmtPct} />
              </div>
            </Section>
          </>
        )}
      </div>
    </DashboardLayout>
  );
}