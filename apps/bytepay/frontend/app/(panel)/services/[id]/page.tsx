import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import {
  getPaymentMethods,
  getService,
  getStorageOverview,
  parseId,
} from '@/packages/core/lib/server/client-area'
import {
  BillingCycle,
  ServicePrice,
} from '@/packages/ui/components/panel/billing'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { ServiceStatusBadge } from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import {
  AlertTriangle,
  ArrowUpRight,
  CalendarClock,
  CalendarPlus,
  ExternalLink,
  type LucideIcon,
  MapPin,
  Wallet,
} from 'lucide-react'
import { getFormatter, getNow, getTranslations } from 'next-intl/server'

import { AutoPay } from './auto-pay'
import { CancelServiceDialog } from './cancel-dialog'
import { RenameServiceDialog } from './rename-dialog'
import { ServiceFunctionButton } from './service-button'
import { type ServiceTab, ServiceView } from './service-view'
import { StorageManager } from './storage/storage-manager'

type Props = {
  params: Promise<{ id: string }>
  searchParams: Promise<{ tab?: string }>
}

const LOCATION_OPTION = /location|region|datacenter|data center/i

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  if (!id) return {}
  const service = await getService(id)
  return { title: service.label }
}

function Fact({
  icon: Icon,
  label,
  children,
  hint,
}: {
  icon: LucideIcon
  label: React.ReactNode
  children: React.ReactNode
  hint?: React.ReactNode
}) {
  return (
    <div className="flex min-w-0 items-start gap-3 rounded-xl border border-border/60 bg-card/60 p-4">
      <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
        <Icon className="size-4" />
      </span>
      <div className="min-w-0">
        <p className="text-xs font-medium text-muted-foreground">{label}</p>
        <div className="truncate text-sm font-semibold">{children}</div>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
    </div>
  )
}

function Section({
  title,
  children,
}: {
  title: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section className="rounded-xl border border-border/60 bg-card/60 p-5">
      <h2 className="mb-4 text-sm font-semibold">{title}</h2>
      {children}
    </section>
  )
}

export default async function ServicePage({ params, searchParams }: Props) {
  const id = parseId((await params).id)
  if (!id) notFound()

  const [service, query, t, format, now] = await Promise.all([
    getService(id),
    searchParams,
    getTranslations(),
    getFormatter(),
    getNow(),
  ])
  const autoPayAvailable =
    service.plan.type === 'recurring' &&
    ['active', 'suspended'].includes(service.status)
  const paymentMethods = autoPayAvailable
    ? (await getPaymentMethods()).methods
    : []
  const date = (value: string) =>
    format.dateTime(new Date(value), { dateStyle: 'medium' })

  const live =
    service.panel_supported &&
    (service.status === 'active' || service.status === 'suspended')
  const storage =
    service.storage && service.status === 'active'
      ? await getStorageOverview(service.id).catch(() => null)
      : null
  const initialTab: ServiceTab =
    (['storage', 'overview', 'console', 'manage', 'billing'] as const).find(
      (tab) => tab === query.tab && (tab !== 'storage' || service.storage)
    ) ?? (service.storage ? 'storage' : 'overview')

  const location = service.config_options.find((option) =>
    LOCATION_OPTION.test(option.name)
  )
  const otherOptions = service.config_options.filter(
    (option) => option !== location
  )
  const renews =
    service.expires_at && service.plan.type === 'recurring'
      ? new Date(service.expires_at)
      : null

  const linkButtons = service.buttons.filter(
    (button) => button.url && /^https?:\/\//i.test(button.url)
  )
  const functionButtons = service.buttons.filter(
    (button) => !button.url && button.function
  )

  const facts = (
    <div
      className={
        location?.value
          ? 'grid grid-cols-2 gap-3 lg:grid-cols-4'
          : 'grid grid-cols-2 gap-3 lg:grid-cols-3'
      }
    >
      <Fact
        icon={Wallet}
        label={t('services.detail.facts.price')}
        hint={<BillingCycle plan={service.plan} />}
      >
        <ServicePrice service={service} />
      </Fact>
      <Fact
        icon={CalendarClock}
        label={t('services.detail.facts.renews')}
        hint={renews ? format.relativeTime(renews, now) : null}
      >
        {renews
          ? date(service.expires_at!)
          : t('services.detail.facts.oneTime')}
      </Fact>
      {location?.value && (
        <Fact icon={MapPin} label={location.name}>
          {location.value}
        </Fact>
      )}
      <Fact icon={CalendarPlus} label={t('services.detail.facts.created')}>
        {date(service.created_at)}
      </Fact>
    </div>
  )

  const overviewExtra = otherOptions.length > 0 && (
    <Section title={t('services.detail.configuration')}>
      <dl className="grid gap-x-6 gap-y-4 sm:grid-cols-2">
        {otherOptions.map((option) => (
          <div key={option.name} className="space-y-1">
            <dt className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
              {option.name}
            </dt>
            <dd className="text-sm font-medium">
              {option.value ?? t('common.none')}
            </dd>
          </div>
        ))}
      </dl>
    </Section>
  )

  const legacyManage = (linkButtons.length > 0 ||
    functionButtons.length > 0) && (
    <div className="grid gap-3 sm:grid-cols-2">
      {linkButtons.map((button) => (
        <Button
          key={button.label}
          asChild
          variant="outline"
          className="h-auto justify-between rounded-xl py-4"
        >
          <a
            href={button.url!}
            target={button.target ?? '_blank'}
            rel="noopener noreferrer"
          >
            {button.label}
            <ExternalLink className="size-4 text-muted-foreground" />
          </a>
        </Button>
      ))}
      {functionButtons.map((button) => (
        <ServiceFunctionButton
          key={button.function}
          serviceId={service.id}
          fn={button.function!}
          label={button.label}
        />
      ))}
    </div>
  )

  const billing = (
    <div className="grid gap-6 lg:grid-cols-2">
      <Section title={t('services.detail.overview')}>
        <dl className="grid gap-4 text-sm">
          <div className="flex items-center justify-between gap-3">
            <dt className="text-muted-foreground">
              {t('services.detail.product')}
            </dt>
            <dd className="text-right font-medium">{service.product.name}</dd>
          </div>
          <div className="flex items-center justify-between gap-3">
            <dt className="text-muted-foreground">
              {t('services.detail.price')}
            </dt>
            <dd className="text-right font-medium">
              <ServicePrice service={service} />
            </dd>
          </div>
          <div className="flex items-center justify-between gap-3">
            <dt className="text-muted-foreground">
              {t('services.detail.billingCycle')}
            </dt>
            <dd className="text-right font-medium">
              <BillingCycle plan={service.plan} />
            </dd>
          </div>
          {renews && (
            <div className="flex items-center justify-between gap-3">
              <dt className="text-muted-foreground">
                {t('services.detail.renewsOn')}
              </dt>
              <dd className="text-right font-medium">
                {date(service.expires_at!)}
              </dd>
            </div>
          )}
        </dl>
      </Section>

      <div className="space-y-6">
        {autoPayAvailable &&
          (paymentMethods.length > 0 || service.billing_agreement) && (
            <Section title={t('services.detail.autoPay')}>
              <AutoPay
                serviceId={service.id}
                current={service.billing_agreement?.id ?? null}
                methods={paymentMethods}
              />
            </Section>
          )}

        {(service.upgradable ||
          service.cancellable ||
          service.upgrade_pending) && (
          <Section title={t('services.detail.plan')}>
            <div className="grid gap-2">
              {service.upgradable && (
                <Button asChild variant="outline" className="justify-between">
                  <Link href={`/services/${service.id}/upgrade`}>
                    {t('services.upgrade.button')}
                    <ArrowUpRight className="size-4 text-muted-foreground" />
                  </Link>
                </Button>
              )}
              {service.upgrade_pending && (
                <p className="text-sm text-muted-foreground">
                  {t('services.upgrade.pending')}
                </p>
              )}
              {service.cancellable && (
                <CancelServiceDialog
                  serviceId={service.id}
                  renewsOn={
                    renews
                      ? format.dateTime(renews, { dateStyle: 'long' })
                      : null
                  }
                />
              )}
            </div>
          </Section>
        )}
      </div>
    </div>
  )

  return (
    <div className="mx-auto max-w-6xl space-y-6">
      <PageHeader
        back={{ href: '/services', label: t('services.title') }}
        title={service.label}
        badge={<ServiceStatusBadge service={service} />}
        description={
          service.product.category
            ? `${service.product.category.name} · ${service.product.name}`
            : service.product.name
        }
        actions={
          <RenameServiceDialog
            serviceId={service.id}
            label={service.label === service.base_label ? '' : service.label}
          />
        }
      />

      {service.outstanding_invoice && (
        <div className="flex flex-col gap-3 rounded-xl border border-amber-500/30 bg-amber-500/5 p-4 sm:flex-row sm:items-center">
          <AlertTriangle className="size-5 shrink-0 text-amber-500" />
          <p className="flex-1 text-sm">{t('services.detail.outstanding')}</p>
          <Button asChild size="sm" variant="outline" className="rounded-full">
            <Link href={`/invoices/${service.outstanding_invoice.id}`}>
              {t('services.detail.viewInvoice')}
            </Link>
          </Button>
        </div>
      )}

      <ServiceView
        serviceId={service.id}
        category={service.product.category}
        productName={service.product.name}
        live={live}
        statusBadge={<ServiceStatusBadge service={service} />}
        legacyDetails={
          service.panel_supported
            ? []
            : service.fields.map((field) => ({
                label: field.label,
                value: field.text,
                copy: true,
                secret: false,
              }))
        }
        facts={facts}
        overviewExtra={overviewExtra}
        storage={
          service.storage ? (
            storage ? (
              <StorageManager serviceId={service.id} initial={storage} />
            ) : (
              <p className="rounded-xl border border-dashed border-border/80 px-6 py-10 text-center text-sm text-muted-foreground">
                {t('storage.unavailable')}
              </p>
            )
          ) : undefined
        }
        legacyManage={legacyManage}
        billing={billing}
        initialTab={initialTab}
      />
    </div>
  )
}
