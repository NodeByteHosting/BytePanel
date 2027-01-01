import type {
  InvoiceDetail,
  InvoiceSummary,
  LookingGlassService,
  Money,
  ServiceStatus,
  ServiceSummary,
  TicketAttachment,
  TicketPriority,
  TicketStatus,
} from './api'

export interface AdminUserRef {
  id: number
  name: string
  email: string
}

export interface AdminDashboard {
  revenue?: {
    days: number
    currency: string
    totals: { currency: string; total: Money; net: Money; previous: Money }[]
    series: { date: string; amount: number }[]
  }
  unpaid_invoices?: { count: number; overdue: number; totals: Money[] }
  services?: { active: number; pending: number; suspended: number; new: number }
  tickets?: {
    open: number
    replied: number
    latest_open: {
      id: number
      subject: string
      priority: TicketPriority
      department: string | null
      user: AdminUserRef | null
      updated_at: string | null
    }[]
  }
  users?: { total: number; new: number }
  orders?: {
    new: number
    latest: {
      id: number
      user: AdminUserRef | null
      products: string[]
      total: Money
      created_at: string | null
    }[]
  }
}

export interface AdminUserRow extends AdminUserRef {
  role: string | null
  email_verified: boolean
  two_factor_enabled: boolean
  active_services_count: number
  created_at: string | null
}

export interface AdminUserDetail extends AdminUserRef {
  first_name: string
  last_name: string
  role: { id: number; name: string } | null
  email_verified: boolean
  two_factor_enabled: boolean
  avatar_url: string | null
  created_at: string | null
  credits: Money[]
  properties: { key: string; name: string | null; value: string | null }[]
  counts: {
    services: number
    active_services: number
    invoices: number
    unpaid_invoices: number
    tickets: number
  }
  outstanding: Money[]
  roles: { id: number; name: string }[] | null
  currencies: string[]
  credit_balances: { currency_code: string; amount: string }[]
  can: {
    update: boolean
    delete: boolean
    credits: boolean
    create_service: boolean
    create_invoice: boolean
    create_ticket: boolean
  }
}

export type AdminServiceRow = ServiceSummary & { user: AdminUserRef | null }

export type AdminServiceAction =
  'create' | 'suspend' | 'unsuspend' | 'terminate'

export interface AdminServiceDetail extends AdminServiceRow {
  order_id: number | null
  unit_price: string
  currency_code: string
  server: { id: number; name: string; extension: string } | null
  billing_agreement: { id: string; name: string } | null
  cancellable: boolean
  cancellation: {
    id: number
    type: string
    reason: string | null
    created_at: string | null
  } | null
  properties: { key: string; name: string | null; value: string | null }[]
  config_options: { name: string; value: string | null }[]
  invoices: {
    id: number
    number: string | null
    status: InvoiceSummary['status']
    total: Money
    due_at: string | null
  }[]
  actions: AdminServiceAction[]
  edit: {
    product_id: number
    plan_id: number
    quantity: number
    coupon_id: number | null
    coupon: string | null
    billing_agreement_id: number | null
    subscription_id: string | null
    expires_at: string | null
    configs: { option_id: number; value_id: number }[]
  }
  can: { update: boolean; delete: boolean }
}

export interface AdminServiceOptions {
  statuses: ServiceStatus[]
  currencies: string[]
  default_currency: string | null
  coupons: { id: number; code: string }[]
  billing_agreements: { id: number; name: string }[]
  products: {
    id: number
    name: string
    category: string | null
    has_server: boolean
    stock: number | null
    plans: {
      id: number
      name: string
      type: string
      prices: { currency_code: string; price: string; setup_fee: string | null }[]
    }[]
    config_options: {
      id: number
      name: string
      type: string
      values: { id: number; name: string }[]
    }[]
  }[]
}

export interface AdminUserService {
  id: number
  name: string | null
  status: ServiceStatus
  price: string
  quantity: number
}

export interface AdminInvoiceOptions {
  currencies: string[]
  default_currency: string | null
  services: AdminUserService[]
}

export interface AdminInvoiceEditItem {
  id: number | null
  description: string
  price: string
  quantity: number
  service_id: number | null
  linked: boolean
}

export type AdminInvoiceRow = InvoiceSummary & { user: AdminUserRef | null }

export interface AdminInvoiceDetail extends InvoiceDetail {
  user: AdminUserRef | null
  transactions_admin: {
    id: number
    amount: Money
    fee: Money | null
    status: string | null
    gateway: string
    reference: string | null
    created_at: string | null
  }[]
  gateways: { id: number; name: string }[]
  edit: {
    number: string | null
    currency_code: string
    due_at: string | null
    items: AdminInvoiceEditItem[]
  }
  can: {
    update: boolean
    delete: boolean
    refund: boolean
    add_payment: boolean
  }
}

export interface AdminTicketRow {
  id: number
  subject: string
  status: TicketStatus
  priority: TicketPriority
  department: string | null
  user: AdminUserRef | null
  assigned_to: AdminUserRef | null
  message_count: number
  last_reply: {
    staff: boolean
    author: string | null
    at: string | null
  } | null
  created_at: string | null
  updated_at: string | null
}

export interface AdminTicketDetail extends AdminTicketRow {
  service: { id: number; label: string; status: ServiceStatus } | null
  can_update: boolean
  can_delete: boolean
  messages: {
    id: number
    staff: boolean
    author: string | null
    author_avatar: string | null
    message: string
    html: string
    attachments: TicketAttachment[]
    created_at: string | null
  }[]
}

export interface AdminTicketOptions {
  statuses: TicketStatus[]
  priorities: TicketPriority[]
  departments: string[]
  staff: AdminUserRef[]
}

export interface AdminRefundItem {
  transaction_id: number
  amount: string
  method: string
  reason: string | null
  invoice_id?: number
}

export interface AdminRefundSummary {
  refunded: AdminRefundItem[]
  manual: AdminRefundItem[]
  credit_clawback?: { purchased: string; removed: string } | null
}

export type FraudStatus = 'APPROVE' | 'REVIEW' | 'REJECT'

export type FraudDecision = 'approve' | 'reject' | 'blacklist'

export interface AdminFraudSummary {
  status: FraudStatus
  score: number | null
  decision: FraudDecision | null
  held: boolean
}

export interface AdminOrderRow {
  id: number
  user: AdminUserRef | null
  products: string[]
  service_count: number
  total: Money
  fraud: AdminFraudSummary | null
  created_at: string | null
}

export interface AdminOrderDetail extends AdminOrderRow {
  services: {
    id: number
    label: string
    status: ServiceStatus
    product: string | null
    plan: string | null
    quantity: number
    price: Money
  }[]
  invoice_ids: number[]
  fraud:
    | (AdminFraudSummary & {
        reference: string | null
        ip_address: string | null
        context: 'checkout' | 'trial' | 'credit'
        country: string | null
        rules: string[]
        decided_by: AdminUserRef | null
        decided_at: string | null
        created_at: string | null
        credits_remaining: number | null
      })
    | null
  can_review: boolean
  has_payments: boolean
}

export interface AdminProductRow {
  id: number
  name: string
  slug: string | null
  hidden: boolean
  stock: number | null
  category: { id: number; name: string; slug: string } | null
  server: string | null
  active_services_count: number
  plans: {
    id: number
    name: string
    type: string
    billing_period: number | null
    billing_unit: string | null
    prices: { currency: string; formatted: string }[]
  }[]
}

export interface AdminCategory {
  id: number
  name: string
  slug: string
  parent: string | null
  parent_id?: number | null
  description?: string | null
  sort?: number | null
  image_url?: string | null
  products_count: number
  children_count?: number
}

export type CouponType = 'percentage' | 'fixed'
export type CouponAppliesTo = 'all' | 'price' | 'setup_fee'

export interface AdminCoupon {
  id: number
  code: string
  type: CouponType
  value: string | number
  applies_to: CouponAppliesTo
  recurring: number | null
  max_uses: number | null
  max_uses_per_user: number | null
  starts_at: string | null
  expires_at: string | null
  uses: number
  products_count: number
  active: boolean
}

export interface AdminCouponDetail extends AdminCoupon {
  product_ids: number[]
}

export interface AdminCouponOptions {
  products: { id: number; name: string; category: string | null }[]
  default_currency: string
}

export interface AdminCurrency {
  code: string
  name: string
  prefix: string | null
  suffix: string | null
  format: string
  example: string
  services_count: number
  default: boolean
}

export interface AdminCurrencies {
  currencies: AdminCurrency[]
  formats: string[]
  default_currency: string
}

export interface AdminTaxRate {
  id: number
  name: string
  rate: number
  country: string
  country_name: string
}

export interface AdminTaxRates {
  tax_rates: AdminTaxRate[]
  countries: { code: string; name: string }[]
  enabled: boolean
  type: string | null
}

export type ExtensionKind = 'gateway' | 'server' | 'other'

export interface AdminExtensionInfo {
  extension: string
  display_name: string
  description: string | null
  version: string | null
  author: string | null
  url: string | null
  icon: string | null
}

export interface AdminExtensionSummary extends AdminExtensionInfo {
  id: number
  name: string
  enabled: boolean
  products_count: number | null
}

export interface AdminExtensionList {
  installed: AdminExtensionSummary[]
  available: AdminExtensionInfo[]
}

export type ExtensionFieldType =
  | 'text'
  | 'password'
  | 'email'
  | 'number'
  | 'textarea'
  | 'select'
  | 'checkbox'
  | 'tags'
  | 'color'
  | 'time'
  | 'placeholder'
  | 'unsupported'
  | 'error'

export type ExtensionFieldValue = string | boolean | string[] | null

export interface AdminExtensionField {
  name: string
  type: ExtensionFieldType
  label: string
  description: string | null
  placeholder?: string | null
  required?: boolean
  multiple?: boolean
  live?: boolean
  disabled?: boolean
  prefix?: string | null
  suffix?: string | null
  options?: { value: string; label: string }[]
  secret?: boolean
  has_value?: boolean
  value?: ExtensionFieldValue
}

export interface AdminExtensionDetail extends AdminExtensionSummary {
  fields: AdminExtensionField[]
  testable: boolean
}

export interface AdminRole {
  id: number
  name: string
  all: boolean
  permissions_count: number
  protected: boolean
  own: boolean
  users_count: number
  created_at: string | null
}

export interface PermissionGroup {
  key: string
  label: string
  permissions: { key: string; label: string }[]
}

export interface AdminRoleDetail extends AdminRole {
  permissions: string[]
  catalog: PermissionGroup[]
}

export interface AdminSettingsGroup {
  key: string
  label: string
  fields: AdminExtensionField[]
}

export interface AdminSettings {
  groups: AdminSettingsGroup[]
  can_update: boolean
}

export interface AdminAudit {
  id: number
  event: string
  subject: string
  subject_id: number
  user: { id: number; name: string; email: string } | null
  changes: { field: string; old: string | null; new: string | null }[]
  ip_address: string | null
  url: string | null
  created_at: string
}

export interface AdminEmailLog {
  id: number
  user_id: number | null
  subject: string
  to: string
  status: string
  error: string | null
  sent_at: string | null
  created_at: string
}

export interface AdminEmailLogDetail extends AdminEmailLog {
  body: string
}

export interface AdminDebugLog {
  id: number
  type: 'exception' | 'http'
  summary: string
  status: number | string | null
  location: string | null
  context: Record<string, unknown> | null
  created_at: string
}

export interface AdminFailedJob {
  id: number
  uuid: string
  job: string
  queue: string
  error: string
  exception: string
  failed_at: string
}

export type PlanType = 'free' | 'one-time' | 'recurring'
export type BillingUnit = 'day' | 'week' | 'month' | 'year'

export interface AdminPlanInput {
  id?: number | null
  name: string
  type: PlanType
  billing_period: number | null
  billing_unit: BillingUnit | null
  services_count?: number
  prices: { currency_code: string; price: string; setup_fee: string | null }[]
}

export interface AdminProductDetail {
  id: number
  name: string
  slug: string
  category_id: number
  description: string | null
  image_url: string | null
  stock: number | null
  per_user_limit: number | null
  allow_quantity: 'disabled' | 'separated' | 'combined'
  email_template: string | null
  hidden: boolean
  services_count: number
  plans: AdminPlanInput[]
  upgrade_ids: number[]
  server_id: number | null
  server_fields: AdminExtensionField[]
}

export interface AdminProductOptions {
  categories: {
    id: number
    name: string
    slug: string
    parent: string | null
  }[]
  servers: { id: number; name: string; extension: string }[]
  currencies: { code: string; prefix: string | null; suffix: string | null }[]
  products: { id: number; name: string }[]
  default_currency: string
}

export interface AdminConfigOption {
  id: number
  name: string
  env_variable: string | null
  type: 'text' | 'number' | 'select' | 'radio' | 'checkbox' | 'slider'
  hidden: boolean
  upgradable: boolean
  sort: number | null
  products_count: number
  children_count: number
}

export interface AdminConfigOptionDetail extends AdminConfigOption {
  description: string | null
  product_ids: number[]
  services_count: number
  children: {
    id: number
    name: string
    env_variable: string
    services_count: number
    plans: AdminPlanInput[]
  }[]
}

export interface AdminConfigOptionOptions {
  products: { id: number; name: string; category: string | null }[]
  currencies: { code: string; prefix: string | null; suffix: string | null }[]
  default_currency: string
}

export type NotificationStatus = 'force' | 'choice_on' | 'choice_off' | 'never'

export interface AdminTemplateRow {
  id: number
  key: string
  name: string
  subject: string
  enabled: boolean
  mail_enabled: NotificationStatus
  in_app_enabled: NotificationStatus
}

export interface AdminTemplate extends AdminTemplateRow {
  edit_preference_message: string | null
  body: string
  cc: string[]
  bcc: string[]
  in_app_title: string | null
  in_app_body: string | null
  in_app_url: string | null
  updated_at: string | null
}

export interface AdminKbCategory {
  id: number
  name: string
  slug: string
  description: string | null
  parent_id: number | null
  sort_order: number
  is_active: boolean
  articles_count: number
  children_count: number
}

export interface AdminKbArticleRow {
  id: number
  category: { id: number; name: string } | null
  title: string
  slug: string
  summary: string | null
  is_active: boolean
  sort_order: number
  published_at: string | null
  view_count: number
  updated_at: string | null
}

export interface AdminKbArticle extends AdminKbArticleRow {
  content: string
}

export interface AdminAnnouncementRow {
  id: number
  title: string
  slug: string
  description: string
  is_active: boolean
  published_at: string | null
  updated_at: string | null
}

export interface AdminAnnouncement extends AdminAnnouncementRow {
  content: string
}

export type TrialDurationUnit = 'minute' | 'hour' | 'day'

export interface AdminFreeTrial {
  id: number
  name: string
  slug: string | null
  description: string | null
  product: { id: number; name: string } | null
  plan: { id: number; name: string } | null
  duration: number
  duration_unit: TrialDurationUnit
  limit_per_user: number
  stock: number | null
  enabled: boolean
  show_to_guests: boolean
  activation_method: 'immediate' | 'manual'
  sort: number | null
  usages_count: number
  active_count: number
}

export interface AdminFreeTrialOptions {
  products: {
    id: number
    name: string
    category: string | null
    plans: { id: number; name: string; type: string }[]
  }[]
}

export interface AdminFreeTrialUsage {
  id: number
  trial: { id: number; name: string } | null
  user: AdminUserRef | null
  service: { id: number; status: string } | null
  ip_address: string | null
  activated_at: string
  expires_at: string
}

export interface AdminAffiliate {
  id: number
  user: AdminUserRef | null
  code: string
  enabled: boolean
  reward: number | null
  effective_reward: number
  visitors: number
  signups: number
  orders: number
  created_at: string
}

export interface AdminAffiliateDetail extends AdminAffiliate {
  earnings: Money[]
  default_reward: number
  paid_invoices: number
  recent_orders: {
    id: number
    user: AdminUserRef | null
    created_at: string
  }[]
}

export interface AdminApiKey {
  id: number
  name: string
  enabled: boolean
  ip_addresses: string[]
  permissions: string[]
  last_used_at: string | null
  created_at: string | null
}

export interface AdminApiKeys {
  keys: AdminApiKey[]
  catalog: PermissionGroup[]
}

export interface AdminOauthClient {
  id: string
  name: string
  redirect_uris: string[]
  created_at: string | null
}

export type CronStatKey =
  | 'invoices_created'
  | 'invoice_charged'
  | 'services_suspended'
  | 'services_terminated'
  | 'tickets_closed'

export interface AdminCronStats {
  last_scheduler_run: string | null
  scheduler_healthy: boolean
  last_cron_run: string | null
  cron_healthy: boolean
  next_cron_run: string
  days: number
  totals: Record<CronStatKey, number>
  series: ({ date: string } & Record<CronStatKey, number>)[]
}

export interface AdminLookingGlassLocation {
  id: number
  source: 'pterodactyl' | 'virtfusion' | 'manual'
  name: string
  country_code: string | null
  city: string | null
  services: LookingGlassService[]
  nodes_count: number
  test_host: string | null
  ipv4: string | null
  ipv6: string | null
  ping_url: string | null
  test_files: { label: string; url: string }[]
  enabled: boolean
  sort: number
  synced_at: string | null
}

export type CustomPropertyType =
  'string' | 'text' | 'number' | 'select' | 'checkbox' | 'radio' | 'date'

export interface AdminCustomProperty {
  id: number
  name: string
  key: string
  model: 'user'
  type: CustomPropertyType
  description: string | null
  allowed_values: string[]
  validation: string | null
  non_editable: boolean
  required: boolean
  show_on_invoice: boolean
  values_count: number
}

export interface AdminCancellation {
  id: number
  type: 'end_of_period' | 'immediate'
  reason: string | null
  created_at: string
  service: {
    id: number
    status: string
    product: string | null
    plan: string | null
    expires_at: string | null
  } | null
  user: AdminUserRef | null
}

export interface AdminDedicatedProduct {
  id: string
  source: 'new' | 'market'
  name: string
  specs: string[]
  traffic: string | null
  price: number
  setup_fee: number
}

export interface AdminDedicatedImport {
  configured: boolean
  error: string | null
  products: AdminDedicatedProduct[]
  categories: { id: number; name: string }[]
  currencies: string[]
}

export interface AdminSystem {
  version: string
  commit: string | null
  latest_version: string | null
  latest_url: string | null
  upstream_ahead: boolean
  environment: {
    go?: string
    database: string
    queue: string
    cache: string
    mail: string
    timezone: string
    debug: boolean
    environment: string
  }
}
