export interface ApiResponse<T> {
  data: T
}

export interface ApiMessage {
  message: string
}

export interface User {
  id: number
  first_name: string
  last_name: string
  name: string
  email: string
  email_verified: boolean
  avatar_url: string | null
  two_factor_enabled: boolean
  is_admin: boolean
  permissions: string[]
  properties: Record<string, string>
  created_at: string
}

export type CaptchaProvider =
  'turnstile' | 'hcaptcha' | 'recaptcha-v2' | 'recaptcha-v3'

export type CustomPropertyType =
  'string' | 'number' | 'date' | 'checkbox' | 'radio' | 'select'

export interface CustomPropertyField {
  key: string
  name: string
  type: CustomPropertyType
  description: string | null
  required: boolean
  allowed_values: string[] | null
}

export interface PanelConfig {
  company_name: string
  logo_url: string | null
  logo_dark_url: string | null
  tos_url: string | null
  registration_enabled: boolean
  email_verification_required: boolean
  captcha: { provider: CaptchaProvider; site_key: string } | null
  oauth_providers: Array<'google' | 'github' | 'discord'>
  registration_properties: CustomPropertyField[]
  features?: {
    knowledgebase: boolean
    announcements: boolean
    discord_link?: boolean
    free_trials?: boolean
    affiliates?: boolean
    looking_glass?: boolean
    fraud_device_check?: boolean
  }
}

export interface KbCategory {
  slug: string
  name: string
  description: string | null
  articles_count: number
}

export interface KbArticleSummary {
  slug: string
  title: string
  summary: string
  category: { slug: string; name: string } | null
  views: number
  updated_at: string | null
  published_at: string | null
}

export interface KbOverview {
  categories: (KbCategory & { children: KbCategory[] })[]
  popular: KbArticleSummary[]
  results: KbArticleSummary[] | null
}

export interface KbCategoryDetail extends KbCategory {
  parent: KbCategory | null
  children: KbCategory[]
  articles: KbArticleSummary[]
}

export interface KbArticle extends KbArticleSummary {
  html: string
  category_parent: KbCategory | null
  previous: { slug: string; title: string } | null
  next: { slug: string; title: string } | null
}

export interface AnnouncementSummary {
  slug: string
  title: string
  description: string
  published_at: string
}

export interface AnnouncementDetail extends AnnouncementSummary {
  html: string
}

export interface SessionIssued {
  token: string
  session_id: string
  expires_at: string | null
  idle_timeout: number
  user: User
}

export interface TwoFactorRequired {
  two_factor_required: true
  challenge: string
  expires_in: number
}

export type LoginResult = SessionIssued | TwoFactorRequired

export interface OAuthStart {
  url: string
  state: string
}

export interface Money {
  amount: string
  currency: string | null
  formatted: string
}

export interface Paginated<T> {
  data: T[]
  meta: {
    current_page: number
    last_page: number
    per_page: number
    total: number
    from: number | null
    to: number | null
  }
}

export type ServiceStatus = 'pending' | 'active' | 'suspended' | 'cancelled'
export type PlanType = 'free' | 'one-time' | 'recurring'
export type BillingUnit = 'day' | 'week' | 'month' | 'year'

export interface ServiceSummary {
  id: number
  label: string
  base_label: string
  status: ServiceStatus
  cancellation_pending: boolean
  product: {
    id: number
    name: string
    category: { id: number; name: string; slug: string } | null
  }
  plan: {
    name: string
    type: PlanType
    billing_period: number
    billing_unit: BillingUnit | null
  }
  price: Money
  quantity: number
  expires_at: string | null
  created_at: string
  upgrade_pending?: boolean
}

export interface ServiceButton {
  label: string
  url: string | null
  function: string | null
  target: string | null
}

export interface ServiceDetail extends ServiceSummary {
  cancellable: boolean
  upgradable: boolean
  outstanding_invoice: { id: number; number: string | null } | null
  billing_agreement: { id: string; name: string } | null
  config_options: { name: string; value: string | null }[]
  buttons: ServiceButton[]
  fields: { label: string; text: string }[]
  views: { name: string; label: string }[]
  panel_supported: boolean
  storage?: boolean
}

export type InvoiceStatus = 'pending' | 'paid' | 'cancelled'
export type TransactionStatus = 'processing' | 'succeeded' | 'failed' | 'refunded'

export interface InvoiceSummary {
  id: number
  number: string | null
  proforma: boolean
  status: InvoiceStatus
  payment_processing: boolean
  total: Money
  remaining: Money
  description: string | null
  item_count: number
  due_at: string | null
  created_at: string
}

export interface InvoiceDetail extends InvoiceSummary {
  issued_to: { name: string; lines: string[] }
  bill_to: string | null
  items: {
    id: number
    description: string
    quantity: number
    price: Money
    total: Money
    service_id: number | null
  }[]
  totals: {
    tax: { name: string | null; rate: number | null; amount: Money } | null
    subtotal: Money
    total: Money
  }
  transactions: {
    id: number
    transaction_id: string | null
    gateway: string | null
    paid_with_credits: boolean
    amount: Money
    status: TransactionStatus
    created_at: string
  }[]
}

export interface DashboardSummary {
  counts: {
    active_services: number
    unpaid_invoices: number
    open_tickets: number
  }
  outstanding: Money[]
  credits: Money[]
  credits_enabled: boolean
  services: ServiceSummary[]
  unpaid_invoices: InvoiceSummary[]
}

export interface AccountPropertyField extends CustomPropertyField {
  value: string | null
  editable: boolean
}

export interface AccountResponse {
  data: User
  meta: { custom_properties: AccountPropertyField[] }
}

export interface PaymentOptions {
  payable: boolean
  credit: Money | null
  gateways: { id: number; name: string; icon: string | null }[]
  saved_methods: {
    id: string
    name: string
    type: string | null
    expiry: string | null
    gateway: string | null
  }[]
  has_recurring_services: boolean
}

export type PaymentAction =
  | { type: 'redirect'; url: string }
  | {
      type: 'stripe'
      client_secret: string
      publishable_key: string
      return_url: string
    }

export type PayResult =
  | { status: 'paid' | 'partial' | 'processing'; invoice: InvoiceSummary }
  | { status: 'action_required'; action: PaymentAction }

export interface ConfirmResult {
  status: InvoiceStatus
  invoice: InvoiceSummary
  last_transaction_failed: boolean
}

export interface CreditOverview {
  enabled: boolean
  balances: Money[]
  currencies: { code: string; prefix: string | null; suffix: string | null }[]
  default_currency: string
  minimum: number
  maximum: number
  maximum_balance: number
  pending_invoice_id: number | null
}

export interface SavedPaymentMethod {
  id: string
  name: string
  type: string | null
  expiry: string | null
  gateway: string | null
  services_count: number
  created_at: string | null
}

export interface PaymentMethodsData {
  methods: SavedPaymentMethod[]
  gateways: { id: number; name: string; icon: string | null }[]
}

export type PaymentMethodSetupAction =
  | { type: 'redirect'; url: string }
  | {
      type: 'stripe_setup'
      client_secret: string
      publishable_key: string
      return_url: string
    }

export interface NotificationPreference {
  key: string
  name: string | null
  mail_controllable: boolean
  in_app_controllable: boolean
  mail_enabled: boolean
  in_app_enabled: boolean
}

export interface SessionInfo {
  id: string
  ip_address: string | null
  device: string
  is_mobile: boolean
  last_activity: string
  current: boolean
  panel: boolean
}

export interface SecurityOverview {
  two_factor_enabled: boolean
  sessions: SessionInfo[]
}

export interface TwoFactorSetup {
  secret: string
  qr_code: string
  expires_in: number
}

export type TicketStatus = 'open' | 'replied' | 'closed'
export type TicketPriority = 'low' | 'medium' | 'high'

export interface TicketSummary {
  id: number
  subject: string
  status: TicketStatus
  priority: TicketPriority
  department: string | null
  service: { id: number; label: string } | null
  message_count: number
  last_reply_at: string
  created_at: string
}

export interface TicketAttachment {
  id: string
  filename: string
  size: number
  mime_type: string | null
  image: boolean
}

export interface TicketMessage {
  id: number
  staff: boolean
  author: string | null
  author_avatar: string | null
  message: string
  html: string
  attachments: TicketAttachment[]
  created_at: string
}

export interface TicketDetail extends TicketSummary {
  client_closing_enabled: boolean
  messages: TicketMessage[]
}

export interface TicketOptions {
  departments: string[]
  priorities: TicketPriority[]
  services: { id: number; label: string; status: ServiceStatus }[]
  client_closing_enabled: boolean
  max_attachments: number
  max_attachment_kb: number
}

export interface StorePrice {
  free: boolean
  available: boolean
  price: Money | null
  setup_fee: Money | null
}

export interface StorePlan {
  id: number
  name: string
  type: PlanType
  billing_period: number
  billing_unit: BillingUnit | null
}

export type ConfigOptionType =
  'select' | 'radio' | 'slider' | 'checkbox' | 'text' | 'number'

export interface StoreConfigOption {
  id: number
  name: string
  description: string | null
  type: ConfigOptionType
  children: { id: number; name: string; prices: Record<string, StorePrice> }[]
}

export interface StoreProduct {
  id: number
  name: string
  slug: string
  category: { slug: string; name: string } | null
  description: string | null
  image_url: string | null
  in_stock: boolean
  stock: number | null
  allow_quantity: 'disabled' | 'separated' | 'combined'
  starting_from: (StorePrice & { plan: StorePlan }) | null
}

export interface StoreProductDetail extends StoreProduct {
  plans: (StorePlan & StorePrice)[]
  config_options: StoreConfigOption[]
}

export interface StoreCategory {
  id: number
  name: string
  slug: string
  description: string | null
  image_url: string | null
}

export interface StoreCategoryDetail extends StoreCategory {
  parent: { slug: string; name: string } | null
  children: StoreCategory[]
  products: StoreProduct[]
}

export interface CheckoutField {
  name: string
  label: string
  type: string
  description: string | null
  required: boolean
  live: boolean
  options:
    | { value: string; label: string; hint: string | null; disabled: boolean }[]
    | null
}

export interface Quote extends StorePrice {
  total: Money | null
  tax: Money | null
}

export interface ConfigurePreview {
  plan_id: number
  config_options: Record<string, string | number | boolean | null>
  checkout_config: Record<string, string | null>
  checkout_fields: CheckoutField[]
  quote: Quote
}

export interface CartItem {
  id: number
  quantity: number
  product: {
    id: number
    name: string
    slug: string
    category_slug: string | null
    category_name?: string | null
    description?: string | null
    image_url: string | null
    allow_quantity: StoreProduct['allow_quantity']
  }
  plan: StorePlan
  config_options: { name: string; value: string }[]
  config_values: Record<string, string | number | boolean | null>
  checkout_config: Record<string, string | null>
  price: Money
  setup_fee: Money | null
  discount: Money | null
  total: Money
}

export interface CartData {
  cart_id: string | null
  currency: string
  items: CartItem[]
  coupon: { code: string; type: string; value: number } | null
  total: Money | null
  tax: Money | null
  tos_url: string | null
}

export interface CheckoutResult {
  cart_id: null
  invoice_id: number | null
  service_ids: number[]
  under_review?: boolean
}

export interface UpgradeOptions {
  product_id: number
  targets: { id: number; name: string; current: boolean; price: Money | null }[]
  config_options: {
    id: number
    name: string
    type: ConfigOptionType
    children: { id: number; name: string }[]
  }[]
  values: Record<string, number | null>
  quote: { amount: Money; credit_on_downgrade: boolean }
}

export interface UpgradeResult {
  status: 'completed' | 'invoiced'
  invoice_id: number | null
  credited: Money | null
}

export type PanelState =
  | 'running'
  | 'starting'
  | 'stopping'
  | 'stopped'
  | 'installing'
  | 'suspended'
  | 'offline'
  | 'unknown'
export type PowerSignal = 'start' | 'stop' | 'restart' | 'kill'

export interface PanelUsage {
  key: string
  label: string
  used: number | null
  limit: number | null
  unit: 'bytes' | 'megabytes' | 'percent' | 'ms' | 'count' | 'cores'
}

export interface PanelDetail {
  label: string
  value: string
  copy: boolean
  secret: boolean
}

export interface PanelActionField {
  name: string
  label: string
  type: 'select' | 'text'
  required?: boolean
  options?: { value: string; label: string; group?: string | null }[]
}

export interface PanelAction {
  id: string
  label: string
  description: string | null
  danger: boolean
  confirm: string | null
  fields: PanelActionField[]
}

export type ServicePanel =
  | { supported: false }
  | { supported: true; available: false; error?: string | null }
  | {
      supported: true
      available: true
      status: { state: PanelState; label: string | null }
      usage: PanelUsage[]
      details: PanelDetail[]
      power: PowerSignal[]
      actions: PanelAction[]
      console?: boolean
      console_type?: 'terminal' | 'vnc'
      links: { label: string; url: string }[]
      refreshed_at: string
    }

export interface PanelActionResult {
  message: string | null
  secret: { label: string; value: string } | null
  secrets?: { label: string; value: string }[]
  url: string | null
}

export interface AppNotification {
  id: number
  title: string
  body: string
  url: string | null
  read: boolean
  created_at: string
}

export interface NotificationSummary {
  unread: number
  latest: AppNotification[]
}

export interface PushConfig {
  supported: boolean
  public_key: string | null
  subscriptions: number
}

export interface DiscordLinkStatus {
  enabled: boolean
  linked: {
    discord_id: string
    username: string
    avatar_url: string | null
    linked_at: string
  } | null
}

export type TrialEligibility =
  | null
  | 'login'
  | 'unavailable'
  | 'used'
  | 'out_of_stock'
  | 'verify_email'
  | 'ip_limit'

export interface FreeTrial {
  slug: string
  name: string
  description: string | null
  duration: number
  duration_unit: 'minute' | 'hour' | 'day'
  manual: boolean
  in_stock: boolean
  product: {
    id: number
    name: string
    slug: string
    category_slug: string | null
  }
  plan: { id: number; name: string }
  eligibility: TrialEligibility
}

export interface AffiliateStatus {
  code_type: 'random' | 'custom'
  reward_percent: number
  cookie_days: number
  affiliate: {
    code: string
    visitors: number
    signups: number
    orders: number
    earnings: Money[]
    recent: { order_id: number; created_at: string; paid: boolean }[]
  } | null
}

export type LookingGlassService = 'game' | 'vps' | 'web'

export interface LookingGlassLocation {
  id: number
  name: string
  country_code: string | null
  city: string | null
  services: LookingGlassService[]
  test_host: string | null
  ipv4: string | null
  ipv6: string | null
  ping_url: string
  test_files: { label: string; url: string }[]
}

export interface StorageCapabilities {
  keys: boolean
  key_scopes: boolean
  key_expiry: boolean
  key_toggle: boolean
  quota: boolean
  usage: boolean
  versioning: boolean
  lifecycle: boolean
  cors: boolean
  public: boolean
  share_revoke: boolean
  tiering: boolean
}

export type StorageKeyAccess = 'full' | 'readwrite' | 'read'

export interface StorageKey {
  accessKey: string
  secretKey: string
  name: string
  enabled: boolean
  missing: boolean
  access: StorageKeyAccess
  prefix: string
  expiresAt: number | null
  expired: boolean
}

export interface StorageSettings {
  public_prefixes: string[]
  expire_rules: { prefix: string; days: number }[]
  noncurrent_days: number | null
  cors: { origins: string[]; methods: string[] }
  versioning: string
  public_allowed: boolean
}

export interface StorageOverview {
  provider: 'rustfs' | 'alarik' | 's3'
  capabilities: StorageCapabilities
  bucket: string
  endpoint: string
  region: string
  quota_bytes: number
  used_bytes: number | null
  max_keys: number
  keys: StorageKey[]
  settings: StorageSettings
  limits: {
    key_expiry_days: number[]
    key_access: StorageKeyAccess[]
    share_expiries: number[]
    public_folders: number
    expire_rules: number
    cors_origins: number
    cors_methods: string[]
    part_size: number
  }
}

export interface StorageFolder {
  prefix: string
  name: string
}

export interface StorageFile {
  key: string
  name: string
  size: number
  lastModified: string
}

export interface StorageListing {
  folders: StorageFolder[]
  files: StorageFile[]
  nextToken: string | null
}

export interface StorageVersion {
  key: string
  versionId: string
  isLatest: boolean
  deleteMarker: boolean
  size: number
  lastModified: string
}

export interface StorageDeletedFile {
  key: string
  name: string
  deletedAt: string
  markerId: string
  size: number
}
