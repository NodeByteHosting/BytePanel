'use server'

import { revalidatePath } from 'next/cache'

import { backend } from '@/packages/core/lib/server/backend'
import type {
  AdminRefundSummary,
  FraudDecision,
} from '@/packages/core/types/admin'

import { type ActionResult, errorMessage } from '../action-utils'

export async function reviewOrderAction(
  orderId: number,
  decision: FraudDecision,
  refund = true
): Promise<ActionResult<AdminRefundSummary | null>> {
  try {
    const { refunds } = await backend<{ refunds: AdminRefundSummary | null }>(
      `admin/orders/${orderId}/review`,
      { method: 'POST', body: { decision, refund } }
    )
    revalidatePath('/admin', 'layout')
    return { ok: true, data: refunds }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function refundInvoiceAction(
  invoiceId: number
): Promise<ActionResult<AdminRefundSummary>> {
  try {
    const { refunds } = await backend<{ refunds: AdminRefundSummary }>(
      `admin/invoices/${invoiceId}/refund`,
      { method: 'POST' }
    )
    revalidatePath('/admin', 'layout')
    return { ok: true, data: refunds }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}
