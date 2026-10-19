import type {
  PaginatedPaymentInvoices,
  PaymentFilters,
  PaymentInvoiceDetail,
} from "../types/paymentApproval";
import { apiJson } from "./httpClient";

export async function getPaymentInvoices(
  filters: PaymentFilters,
  page: number,
  limit: number
): Promise<PaginatedPaymentInvoices> {
  const params = new URLSearchParams();
  if (filters.status) params.set("status", filters.status);
  if (filters.search) params.set("search", filters.search);
  params.set("page", String(page));
  params.set("limit", String(limit));

  return apiJson<PaginatedPaymentInvoices>(
    `/payment-approvals?${params.toString()}`,
    {},
    "Failed to fetch payment approvals"
  );
}

export async function getPaymentInvoiceDetail(id: number): Promise<PaymentInvoiceDetail> {
  return apiJson<PaymentInvoiceDetail>(
    `/payment-approvals/${id}`,
    {},
    "Failed to fetch invoice detail"
  );
}

export async function approvePayment(
  id: number,
  verifiedLineItemIds: number[],
  comment?: string,
  dueDate?: string
): Promise<PaymentInvoiceDetail> {
  return apiJson<PaymentInvoiceDetail>(
    `/payment-approvals/${id}/approve`,
    {
      method: "POST",
      body: JSON.stringify({
        verifiedLineItemIds,
        comment: comment || undefined,
        dueDate: dueDate || undefined,
      }),
    },
    "Failed to approve payment"
  );
}

export async function markPaymentPaid(id: number, comment?: string): Promise<PaymentInvoiceDetail> {
  return apiJson<PaymentInvoiceDetail>(
    `/payment-approvals/${id}/mark-paid`,
    {
      method: "POST",
      body: JSON.stringify({ comment: comment || undefined }),
    },
    "Failed to mark as paid"
  );
}

