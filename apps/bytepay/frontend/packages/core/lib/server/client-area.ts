import { headers } from 'next/headers'
import { notFound, redirect } from 'next/navigation'

import type {
  AccountResponse,
  AffiliateStatus,
  AnnouncementDetail,
  AnnouncementSummary,
  ApiResponse,
  AppNotification,
  CartData,
  CreditOverview,
  DashboardSummary,
  DiscordLinkStatus,
  FreeTrial,
  InvoiceDetail,
  InvoiceStatus,
  InvoiceSummary,
  KbArticle,
  KbCategoryDetail,
  KbOverview,
  LookingGlassLocation,
  NotificationPreference,
  Paginated,
  PaymentMethodsData,
  PaymentOptions,
  SecurityOverview,
  ServiceDetail,
  ServiceStatus,
  ServiceSummary,
  StorageOverview,
  StoreCategory,
  StoreCategoryDetail,
  StoreProductDetail,
  TicketDetail,
  TicketOptions,
  TicketStatus,
  TicketSummary,
  UpgradeOptions,
} from '@/packages/core/types/api'
import 'server-only'

import { PATHNAME_HEADER } from '../session-cookies'
import { safeNext } from './auth'
import { BackendError, backend as request } from './backend'

async function backend<T>(...args: Parameters<typeof request>): Promise<T> {
  try {
    return await request<T>(...args)
  } catch (error) {
    if (error instanceof BackendError && error.isUnauthenticated) {
      const next = safeNext((await headers()).get(PATHNAME_HEADER))
      redirect(
        `/auth/expired${next ? `?next=${encodeURIComponent(next)}` : ''}`
      )
    }
    throw error
  }
}

async function orNotFound<T>(request: Promise<T>): Promise<T> {
  try {
    return await request
  } catch (error) {
    if (error instanceof BackendError && error.isNotFound) notFound()
    throw error
  }
}

export function parseId(value: string | undefined): number | null {
  return value && /^\d+$/.test(value) ? Number(value) : null
}

export async function getDashboard() {
  const { data } = await backend<ApiResponse<DashboardSummary>>('dashboard')
  return data
}

export function listServices(params: {
  status?: ServiceStatus
  page?: number
}) {
  return backend<Paginated<ServiceSummary>>('services', { query: params })
}

export async function getService(id: number) {
  const { data } = await orNotFound(
    backend<ApiResponse<ServiceDetail>>(`services/${id}`)
  )
  return data
}

export function listInvoices(params: {
  status?: InvoiceStatus
  page?: number
}) {
  return backend<Paginated<InvoiceSummary>>('invoices', { query: params })
}

export async function getInvoice(id: number) {
  const { data } = await orNotFound(
    backend<ApiResponse<InvoiceDetail>>(`invoices/${id}`)
  )
  return data
}

export function getAccount() {
  return backend<AccountResponse>('account')
}

export async function getPaymentOptions(invoiceId: number) {
  const { data } = await backend<ApiResponse<PaymentOptions>>(
    `invoices/${invoiceId}/payment-options`
  )
  return data
}

export async function getSecurity() {
  const { data } =
    await backend<ApiResponse<SecurityOverview>>('account/security')
  return data
}

export function listTickets(params: { status?: TicketStatus; page?: number }) {
  return backend<Paginated<TicketSummary>>('tickets', { query: params })
}

export async function getTicketOptions() {
  const { data } =
    await backend<ApiResponse<TicketOptions>>('tickets/options')
  return data
}

export async function getTicket(id: number) {
  const { data } = await orNotFound(
    backend<ApiResponse<TicketDetail>>(`tickets/${id}`)
  )
  return data
}

export async function listStoreCategories() {
  const { data } = await backend<ApiResponse<StoreCategory[]>>(
    'store/categories',
    { cart: true }
  )
  return data
}

export async function getStoreCategory(slug: string) {
  const { data } = await orNotFound(
    backend<ApiResponse<StoreCategoryDetail>>(
      `store/categories/${encodeURIComponent(slug)}`,
      { cart: true }
    )
  )
  return data
}

export async function getStoreProduct(category: string, product: string) {
  const { data } = await orNotFound(
    backend<ApiResponse<StoreProductDetail>>(
      `store/products/${encodeURIComponent(category)}/${encodeURIComponent(product)}`,
      { cart: true }
    )
  )
  return data
}

export async function getCart() {
  const { data } = await backend<ApiResponse<CartData>>('cart', {
    cart: true,
  })
  return data
}

export async function getUpgradeOptions(serviceId: number) {
  const { data } = await backend<ApiResponse<UpgradeOptions>>(
    `services/${serviceId}/upgrade`
  )
  return data
}

export async function getCredits() {
  const { data } =
    await backend<ApiResponse<CreditOverview>>('account/credits')
  return data
}

export async function getPaymentMethods() {
  const { data } = await backend<ApiResponse<PaymentMethodsData>>(
    'account/payment-methods'
  )
  return data
}

export async function getNotificationPreferences() {
  const { data } = await backend<ApiResponse<NotificationPreference[]>>(
    'account/notifications'
  )
  return data
}

export async function getKnowledgebase(search?: string) {
  const { data } = await orNotFound(
    backend<ApiResponse<KbOverview>>('knowledgebase', {
      query: { search: search || undefined },
    })
  )
  return data
}

export async function getKbCategory(slug: string) {
  const { data } = await orNotFound(
    backend<ApiResponse<KbCategoryDetail>>(
      `knowledgebase/categories/${encodeURIComponent(slug)}`
    )
  )
  return data
}

export async function getKbArticle(slug: string) {
  const { data } = await orNotFound(
    backend<ApiResponse<KbArticle>>(
      `knowledgebase/articles/${encodeURIComponent(slug)}`
    )
  )
  return data
}

export async function getStorageOverview(serviceId: number) {
  const { data } = await backend<ApiResponse<StorageOverview>>(
    `services/${serviceId}/storage`
  )
  return data
}

export async function getLookingGlass() {
  const { data } = await orNotFound(
    backend<ApiResponse<LookingGlassLocation[]>>('looking-glass')
  )
  return data
}

export function listAnnouncements(page = 1, perPage = 10) {
  return orNotFound(
    backend<Paginated<AnnouncementSummary>>('announcements', {
      query: { page, per_page: perPage },
    })
  )
}

export async function getAnnouncement(slug: string) {
  const { data } = await orNotFound(
    backend<ApiResponse<AnnouncementDetail>>(
      `announcements/${encodeURIComponent(slug)}`
    )
  )
  return data
}

export function listNotifications(page = 1, unread = false) {
  return backend<Paginated<AppNotification> & { meta: { unread: number } }>(
    'notifications',
    { query: { page, unread: unread || undefined } }
  )
}

export async function getDiscordLink() {
  const { data } =
    await backend<ApiResponse<DiscordLinkStatus>>('account/discord')
  return data
}

export async function listFreeTrials() {
  const { data } = await backend<ApiResponse<FreeTrial[]>>('free-trials')
  return data
}

export async function getFreeTrial(slug: string) {
  const { data } = await orNotFound(
    backend<ApiResponse<FreeTrial>>(`free-trials/${encodeURIComponent(slug)}`)
  )
  return data
}

export async function getAffiliate() {
  const { data } = await orNotFound(
    backend<ApiResponse<AffiliateStatus>>('account/affiliate')
  )
  return data
}

export { backend as pageRequest, orNotFound }
