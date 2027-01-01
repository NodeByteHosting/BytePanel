import type { User } from '@/packages/core/types/api'

export function can(
  user: Pick<User, 'is_admin' | 'permissions'>,
  permission: string
): boolean {
  return (
    user.is_admin &&
    (user.permissions.includes('*') || user.permissions.includes(permission))
  )
}

export const ADMIN_SECTIONS = [
  { href: '/admin/users', key: 'users', permission: 'admin.users.viewAny' },
  {
    href: '/admin/services',
    key: 'services',
    permission: 'admin.services.viewAny',
  },
  {
    href: '/admin/invoices',
    key: 'invoices',
    permission: 'admin.invoices.viewAny',
  },
  {
    href: '/admin/tickets',
    key: 'tickets',
    permission: 'admin.tickets.viewAny',
  },
  { href: '/admin/orders', key: 'orders', permission: 'admin.orders.viewAny' },
  {
    href: '/admin/cancellations',
    key: 'cancellations',
    permission: 'admin.service_cancellations.viewAny',
  },
  {
    href: '/admin/products',
    key: 'products',
    permission: 'admin.products.viewAny',
  },
  {
    href: '/admin/knowledgebase',
    key: 'knowledgebase',
    permission: [
      'admin.knowledgebase.articles.view',
      'admin.knowledgebase.categories.view',
    ],
    group: 'content',
    feature: 'knowledgebase',
  },
  {
    href: '/admin/announcements',
    key: 'announcements',
    permission: 'admin.announcements.view',
    group: 'content',
    feature: 'announcements',
  },
  {
    href: '/admin/free-trials',
    key: 'freeTrials',
    permission: 'extensions.Others.FreeTrial.view',
    group: 'content',
    feature: 'free_trials',
  },
  {
    href: '/admin/affiliates',
    key: 'affiliates',
    permission: 'admin.affiliates.view',
    group: 'content',
    feature: 'affiliates',
  },
  {
    href: '/admin/settings',
    key: 'settings',
    permission: 'admin.settings.view',
    group: 'config',
  },
  {
    href: '/admin/categories',
    key: 'categories',
    permission: 'admin.categories.viewAny',
    group: 'config',
  },
  {
    href: '/admin/config-options',
    key: 'configOptions',
    permission: 'admin.config_options.viewAny',
    group: 'config',
  },
  {
    href: '/admin/templates',
    key: 'templates',
    permission: 'admin.email_templates.viewAny',
    group: 'config',
  },
  {
    href: '/admin/coupons',
    key: 'coupons',
    permission: 'admin.coupons.viewAny',
    group: 'config',
  },
  {
    href: '/admin/currencies',
    key: 'currencies',
    permission: 'admin.currencies.viewAny',
    group: 'config',
  },
  {
    href: '/admin/tax-rates',
    key: 'taxRates',
    permission: 'admin.tax_rates.viewAny',
    group: 'config',
  },
  {
    href: '/admin/roles',
    key: 'roles',
    permission: 'admin.roles.viewAny',
    group: 'config',
  },
  {
    href: '/admin/gateways',
    key: 'gateways',
    permission: 'admin.gateways.viewAny',
    group: 'config',
  },
  {
    href: '/admin/servers',
    key: 'servers',
    permission: 'admin.servers.viewAny',
    group: 'config',
  },
  {
    href: '/admin/extensions',
    key: 'extensions',
    permission: 'admin.extensions.viewAny',
    group: 'config',
  },
  {
    href: '/admin/api-keys',
    key: 'apiKeys',
    permission: 'admin.api_keys.viewAny',
    group: 'config',
  },
  {
    href: '/admin/oauth-clients',
    key: 'oauthClients',
    permission: 'admin.oauth_clients.viewAny',
    group: 'config',
  },
  {
    href: '/admin/cron',
    key: 'cron',
    permission: 'admin.cron_stats.view',
    group: 'config',
  },
  {
    href: '/admin/looking-glass',
    key: 'lookingGlass',
    permission: 'admin.looking_glass.viewAny',
    group: 'config',
  },
  {
    href: '/admin/custom-properties',
    key: 'customProperties',
    permission: 'admin.custom_properties.viewAny',
    group: 'config',
  },
  {
    href: '/admin/system',
    key: 'system',
    permission: 'admin.updates.update',
    group: 'config',
  },
  {
    href: '/admin/logs',
    key: 'logs',
    permission: [
      'admin.audits.viewAny',
      'admin.email_logs.viewAny',
      'admin.debug_logs.view',
      'admin.failed_jobs.viewAny',
    ],
    group: 'config',
  },
] as const

export function canAny(
  user: Pick<User, 'is_admin' | 'permissions'>,
  permission: string | readonly string[]
): boolean {
  return typeof permission === 'string'
    ? can(user, permission)
    : permission.some((entry) => can(user, entry))
}
