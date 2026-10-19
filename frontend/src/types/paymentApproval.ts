export const PAYMENT_STATUSES = [
  "Pending Approval",
  "Partially Approved",
  "Approved",
  "Paid",
  "Changed After Approval",
] as const;

export interface PaymentInvoice {
  id: number;
  supplier_name: string;
  invoice_no: string;
  invoice_date: string | null;
  line_count: number;
  total_qty: number;
  base_cost: number;
  other_charges: number;
  total_excl_gst: number | null;
  total_payable: number | null;
  gst_amount: number | null;
  unreceived_excl: number | null;
  selling_total: number | null;
  gross_profit: number | null;
  gross_margin_pct: number | null;
  unlinked_lines: number;
  status: string;
  payment_status: string; // Unpaid | Part Paid | Paid
  approval_batches: number;
  approved_total: number;
  paid_total: number;
  outstanding_approval: number | null;
  approved_by: string | null;
  approved_at: string | null;
  due_date: string | null;
  paid_at: string | null;
  can_approve: boolean;
  can_pay: boolean;
}

export interface PaymentLine {
  line_item_id: number;
  vendor_code: string | null;
  item_code: string | null;
  order_no: string | null;
  dealer_name: string | null;
  sales_id: number | null;
  sale_qty: number | null;
  quantity: number | null;
  cost_price: number | null;
  total_cost: number | null;
  other_charges: number | null;
  selling_total: number | null;
  verified: boolean; // already covered by an earlier approval
}

export interface Delivery {
  purchase_id: number;
  invoice_id: number;
  invoice_no: string;
  invoice_date: string | null;
  qty: number | null;
  invoice_status: string;
  this_invoice: boolean;
}

export interface OrderItemQty {
  item: string;
  sold_qty: number;
  bought_qty: number;
  bought_on_invoice: number;
  pending_qty: number;
  state: string; // Complete | Partly received | Not received | Excess
  deliveries: Delivery[];
}

export interface OrderContext {
  order_no: string;
  dealer_name: string | null;
  order_date: string | null;
  sales_total: number;
  cost: number;
  profit: number | null;
  margin_pct: number | null;
  margin_status: string;
  invoice_count: number;
  invoices_paid: number;
  items: OrderItemQty[];
}

export interface PaymentInvoiceDetail extends PaymentInvoice {
  line_items: PaymentLine[];
  order_context: OrderContext[];
}

export interface PaginatedPaymentInvoices {
  orders: PaymentInvoice[];
  page: number;
  limit: number;
  total: number;
  total_pages: number;
}

export interface PaymentFilters {
  status?: string;
  search?: string;
}