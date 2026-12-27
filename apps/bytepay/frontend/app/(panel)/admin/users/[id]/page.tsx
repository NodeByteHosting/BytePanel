import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import { getAdminUser, requireAdmin } from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Button } from '@/packages/ui/components/ui/button'
import { KeyRound, Plus, ShieldCheck, ShieldOff } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { ConfirmAction } from '../../_components/confirm-action'
import {
  deleteUserAction,
  resetTwoFactorAction,
  sendPasswordResetAction,
} from '../../manage-actions'
import { CreditsForm } from './credits-form'
import { UserForm } from './user-form'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminUser(id)).name } : {}
}

export default async function AdminUserPage({ params }: Props) {
  const admin = await requireAdmin('admin.users.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [user, t, tNav, tManage, format] = await Promise.all([
    getAdminUser(id),
    getTranslations('admin.users'),
    getTranslations('admin.nav'),
    getTranslations('admin.manage'),
    getFormatter(),
  ])
  const creates = [
    user.can.create_service && {
      href: `/admin/services/new?user_id=${user.id}`,
      label: tManage('newService'),
    },
    user.can.create_invoice && {
      href: `/admin/invoices/new?user_id=${user.id}`,
      label: tManage('newInvoice'),
    },
    user.can.create_ticket && {
      href: `/admin/tickets/new?user_id=${user.id}`,
      label: tManage('newTicket'),
    },
  ].filter(
    (entry): entry is { href: string; label: string } => entry !== false
  )

  return (
    <>
      <PageHeader
        back={{ href: '/admin/users', label: t('title') }}
        title={user.name}
        badge={
          user.role && (
            <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-medium text-primary">
              <ShieldCheck className="size-3" />
              {user.role.name}
            </span>
          )
        }
        description={[
          `#${user.id}`,
          user.email,
          user.created_at &&
            format.dateTime(new Date(user.created_at), { dateStyle: 'medium' }),
        ]
          .filter(Boolean)
          .join(' · ')}
        actions={
          <>
            {creates.map((entry) => (
              <Button
                key={entry.href}
                asChild
                variant="outline"
                className="rounded-full"
              >
                <Link href={entry.href}>
                  <Plus className="size-4" />
                  {entry.label}
                </Link>
              </Button>
            ))}
            {user.can.delete && (
              <DeleteButton
                action={deleteUserAction.bind(null, user.id)}
                title={tManage('deleteUserTitle', { name: user.name })}
                description={tManage('deleteUserConfirm')}
                redirectTo="/admin/users"
              />
            )}
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <SectionCard title={t('profile')}>
          <UserForm
            user={user}
            canUpdate={can(admin, 'admin.users.update')}
            isSelf={admin.id === user.id}
          />
        </SectionCard>

        <div className="space-y-6">
          <SectionCard title={t('counts')}>
            <dl className="grid gap-4 text-sm">
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">
                  {t('servicesCount', {
                    active: user.counts.active_services,
                    total: user.counts.services,
                  })}
                </dt>
                {can(admin, 'admin.services.viewAny') && (
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="rounded-full"
                  >
                    <Link href={`/admin/services?user_id=${user.id}`}>
                      {tNav('services')}
                    </Link>
                  </Button>
                )}
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">
                  {t('invoicesCount', {
                    unpaid: user.counts.unpaid_invoices,
                    total: user.counts.invoices,
                  })}
                </dt>
                {can(admin, 'admin.invoices.viewAny') && (
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="rounded-full"
                  >
                    <Link href={`/admin/invoices?user_id=${user.id}`}>
                      {tNav('invoices')}
                    </Link>
                  </Button>
                )}
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">
                  {t('ticketsCount', { count: user.counts.tickets })}
                </dt>
                {can(admin, 'admin.tickets.viewAny') && (
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="rounded-full"
                  >
                    <Link href={`/admin/tickets?user_id=${user.id}`}>
                      {tNav('tickets')}
                    </Link>
                  </Button>
                )}
              </div>
              {user.outstanding.length > 0 && (
                <div className="flex items-center justify-between gap-3">
                  <dt className="text-muted-foreground">{t('outstanding')}</dt>
                  <dd className="font-semibold text-amber-600 dark:text-amber-400">
                    {user.outstanding
                      .map((money) => money.formatted)
                      .join(' + ')}
                  </dd>
                </div>
              )}
              {user.credits.length > 0 && (
                <div className="flex items-center justify-between gap-3">
                  <dt className="text-muted-foreground">{t('credit')}</dt>
                  <dd className="font-semibold">
                    {user.credits.map((money) => money.formatted).join(' + ')}
                  </dd>
                </div>
              )}
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">{t('twoFactor')}</dt>
                <dd>{user.two_factor_enabled ? '✓' : '—'}</dd>
              </div>
            </dl>
          </SectionCard>

          {user.can.credits && user.currencies.length > 0 && (
            <SectionCard title={t('credit')}>
              <CreditsForm user={user} />
            </SectionCard>
          )}

          {user.can.update && (
            <SectionCard title={tManage('security')}>
              <div className="flex flex-wrap gap-2">
                <ConfirmAction
                  action={sendPasswordResetAction.bind(null, user.id)}
                  label={tManage('sendReset')}
                  icon={<KeyRound className="size-4" />}
                  title={tManage('sendResetTitle')}
                  description={tManage('sendResetConfirm', {
                    email: user.email,
                  })}
                  confirm={tManage('send')}
                  success={tManage('resetSent')}
                />
                {user.two_factor_enabled && (
                  <ConfirmAction
                    action={resetTwoFactorAction.bind(null, user.id)}
                    label={tManage('resetTwoFactor')}
                    icon={<ShieldOff className="size-4" />}
                    title={tManage('resetTwoFactorTitle')}
                    description={tManage('resetTwoFactorConfirm')}
                    confirm={tManage('reset')}
                    success={tManage('twoFactorReset')}
                  />
                )}
              </div>
            </SectionCard>
          )}

          {user.properties.length > 0 && (
            <SectionCard title={t('properties')}>
              <dl className="grid gap-3 text-sm">
                {user.properties.map((property) => (
                  <div key={property.key} className="grid gap-0.5">
                    <dt className="text-xs uppercase tracking-wide text-muted-foreground">
                      {property.name ?? property.key}
                    </dt>
                    <dd className="break-words">{property.value || '—'}</dd>
                  </div>
                ))}
              </dl>
            </SectionCard>
          )}
        </div>
      </div>
    </>
  )
}
