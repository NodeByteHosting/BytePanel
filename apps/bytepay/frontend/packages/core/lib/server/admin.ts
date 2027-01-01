import { notFound } from 'next/navigation'

import type {
  AdminAffiliate,
  AdminAffiliateDetail,
  AdminAnnouncement,
  AdminAnnouncementRow,
  AdminApiKeys,
  AdminAudit,
  AdminCancellation,
  AdminCategory,
  AdminConfigOption,
  AdminConfigOptionDetail,
  AdminConfigOptionOptions,
  AdminCoupon,
  AdminCouponDetail,
  AdminCouponOptions,
  AdminCronStats,
  AdminCurrencies,
  AdminCustomProperty,
  AdminDashboard,
  AdminDebugLog,
  AdminDedicatedImport,
  AdminEmailLog,
  AdminEmailLogDetail,
  AdminExtensionDetail,
  AdminExtensionField,
  AdminExtensionList,
  AdminFailedJob,
  AdminFreeTrial,
  AdminFreeTrialOptions,
  AdminFreeTrialUsage,
  AdminInvoiceDetail,
  AdminInvoiceOptions,
  AdminInvoiceRow,
  AdminKbArticle,
  AdminKbArticleRow,
  AdminKbCategory,
  AdminLookingGlassLocation,
  AdminOauthClient,
  AdminOrderDetail,
  AdminOrderRow,
  AdminProductDetail,
  AdminProductOptions,
  AdminProductRow,
  AdminRole,
  AdminRoleDetail,
  AdminServiceDetail,
  AdminServiceOptions,
  AdminServiceRow,
  AdminSettings,
  AdminSystem,
  AdminTaxRates,
  AdminTemplate,
  AdminTemplateRow,
  AdminTicketDetail,
  AdminTicketOptions,
  AdminTicketRow,
  AdminUserDetail,
  AdminUserRow,
  ExtensionKind,
  PermissionGroup,
} from '@/packages/core/types/admin'
import type { ApiResponse, Paginated } from '@/packages/core/types/api'
import 'server-only'

import { can } from '../permissions'
import { requireUser } from './auth'
import { orNotFound, pageRequest } from './client-area'
import { BackendError } from './backend'

type Query = Record<string, string | number | boolean | undefined>

export async function requireAdmin(permission?: string) {
  const user = await requireUser()
  if (!user.is_admin || (permission && !can(user, permission))) notFound()
  return user
}

async function one<T>(path: string) {
  const { data } = await orNotFound(
    pageRequest<ApiResponse<T>>(`admin/${path}`)
  )
  return data
}

async function oneWith<T>(path: string, query: Query) {
  const { data } = await orNotFound(
    pageRequest<ApiResponse<T>>(`admin/${path}`, { query })
  )
  return data
}

function list<T>(path: string, query: Query) {
  return pageRequest<Paginated<T>>(`admin/${path}`, { query })
}

export const getAdminDashboard = () => one<AdminDashboard>('dashboard')

export const listAdminUsers = (query: Query) =>
  list<AdminUserRow>('users', query)
export const getAdminUser = (id: number) => one<AdminUserDetail>(`users/${id}`)

export const listAdminServices = (query: Query) =>
  list<AdminServiceRow>('services', query)
export const getAdminService = (id: number) =>
  one<AdminServiceDetail>(`services/${id}`)
export const getAdminServiceOptions = (userId?: number) =>
  oneWith<AdminServiceOptions>('services/options', { user_id: userId })

export const listAdminInvoices = (query: Query) =>
  list<AdminInvoiceRow>('invoices', query)
export const getAdminInvoice = (id: number) =>
  one<AdminInvoiceDetail>(`invoices/${id}`)
export const getAdminInvoiceOptions = (userId?: number) =>
  oneWith<AdminInvoiceOptions>('invoices/options', { user_id: userId })

export const listAdminTickets = (query: Query) =>
  list<AdminTicketRow>('tickets', query)
export const getAdminTicket = (id: number) =>
  one<AdminTicketDetail>(`tickets/${id}`)
export const getAdminTicketOptions = () =>
  one<AdminTicketOptions>('tickets/options')

export const listAdminOrders = (query: Query) =>
  list<AdminOrderRow>('orders', query)
export const getAdminOrder = (id: number) =>
  one<AdminOrderDetail>(`orders/${id}`)

export const listAdminProducts = (query: Query) =>
  list<AdminProductRow>('products', query)
export const getAdminCategories = () => one<AdminCategory[]>('categories')

export const listAdminCoupons = (query: Query) =>
  list<AdminCoupon>('coupons', query)
export const getAdminCoupon = (id: number) =>
  one<AdminCouponDetail>(`coupons/${id}`)
export const getAdminCouponOptions = () =>
  one<AdminCouponOptions>('coupons/options')

export const getAdminCurrencies = () => one<AdminCurrencies>('currencies')

export const getAdminTaxRates = () => one<AdminTaxRates>('tax-rates')

export const getAdminExtensions = (type: ExtensionKind) =>
  one<AdminExtensionList>(`extensions/${type}`)
export const getAdminExtension = (type: ExtensionKind, id: number) =>
  one<AdminExtensionDetail>(`extensions/${type}/${id}`)

export async function getAdminExtensionSchema(
  type: ExtensionKind,
  extension: string
) {
  try {
    const { data } = await pageRequest<
      ApiResponse<{ fields: AdminExtensionField[] }>
    >(`admin/extensions/${type}/schema`, {
      method: 'POST',
      body: { extension, values: {} },
    })
    return data.fields
  } catch (error) {
    if (error instanceof BackendError && error.isValidation) notFound()
    throw error
  }
}

export const listAdminRoles = () => one<AdminRole[]>('roles')
export const getAdminRole = (id: number) => one<AdminRoleDetail>(`roles/${id}`)
export const getAdminRoleOptions = () =>
  one<{ catalog: PermissionGroup[] }>('roles/options')

export const getAdminSettings = () => one<AdminSettings>('settings')

export const listAdminAudits = (query: Query) =>
  list<AdminAudit>('logs/audits', query)
export const listAdminEmailLogs = (query: Query) =>
  list<AdminEmailLog>('logs/emails', query)
export const getAdminEmailLog = (id: number) =>
  one<AdminEmailLogDetail>(`logs/emails/${id}`)
export const listAdminDebugLogs = (query: Query) =>
  list<AdminDebugLog>('logs/debug', query)
export const getAdminDebugLog = (id: number) =>
  one<AdminDebugLog>(`logs/debug/${id}`)
export const listAdminFailedJobs = (query: Query) =>
  list<AdminFailedJob>('logs/failed-jobs', query)

export const getAdminProduct = (id: number) =>
  one<AdminProductDetail>(`products/${id}`)
export const getAdminProductOptions = () =>
  one<AdminProductOptions>('products/options')

export const listAdminConfigOptions = (query: Query) =>
  list<AdminConfigOption>('config-options', query)
export const getAdminConfigOption = (id: number) =>
  one<AdminConfigOptionDetail>(`config-options/${id}`)
export const getAdminConfigOptionOptions = () =>
  one<AdminConfigOptionOptions>('config-options/options')

export const listAdminTemplates = () =>
  one<AdminTemplateRow[]>('notification-templates')
export const getAdminTemplate = (id: number) =>
  one<AdminTemplate>(`notification-templates/${id}`)

export const getAdminKbCategories = () =>
  one<AdminKbCategory[]>('knowledgebase/categories')
export const listAdminKbArticles = (query: Query) =>
  list<AdminKbArticleRow>('knowledgebase/articles', query)
export const getAdminKbArticle = (id: number) =>
  one<AdminKbArticle>(`knowledgebase/articles/${id}`)

export const listAdminAnnouncements = (query: Query) =>
  list<AdminAnnouncementRow>('announcements', query)
export const getAdminAnnouncement = (id: number) =>
  one<AdminAnnouncement>(`announcements/${id}`)

export const getAdminFreeTrials = () => one<AdminFreeTrial[]>('free-trials')
export const getAdminFreeTrialOptions = () =>
  one<AdminFreeTrialOptions>('free-trials/options')
export const listAdminFreeTrialUsages = (query: Query) =>
  list<AdminFreeTrialUsage>('free-trials/usages', query)

export const listAdminAffiliates = (query: Query) =>
  pageRequest<Paginated<AdminAffiliate> & { default_reward: number }>(
    'admin/affiliates',
    { query }
  )
export const getAdminAffiliate = (id: number) =>
  one<AdminAffiliateDetail>(`affiliates/${id}`)

export const getAdminApiKeys = () => one<AdminApiKeys>('api-keys')
export const getAdminOauthClients = () =>
  one<AdminOauthClient[]>('oauth-clients')
export async function getAdminCronStats(days: number) {
  const { data } = await orNotFound(
    pageRequest<ApiResponse<AdminCronStats>>('admin/cron', {
      query: { days },
    })
  )
  return data
}

export const getAdminLookingGlass = () =>
  one<AdminLookingGlassLocation[]>('looking-glass')

export const getAdminCustomProperties = () =>
  one<AdminCustomProperty[]>('custom-properties')
export const listAdminCancellations = (query: Query) =>
  list<AdminCancellation>('cancellations', query)
export const getAdminSystem = () => one<AdminSystem>('system')

export async function getAdminDedicatedImport(refresh = false) {
  const { data } = await orNotFound(
    pageRequest<ApiResponse<AdminDedicatedImport>>('admin/dedicated-import', {
      query: { refresh: refresh || undefined },
    })
  )
  return data
}
