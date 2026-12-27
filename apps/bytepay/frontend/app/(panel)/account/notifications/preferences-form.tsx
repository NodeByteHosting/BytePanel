'use client'

import { useState, useTransition } from 'react'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { NotificationPreference } from '@/packages/core/types/api'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Bell } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { updateNotificationsAction } from '../billing-actions'

type Channel = 'mail_enabled' | 'in_app_enabled'

export function PreferencesForm({
  initial,
}: {
  initial: NotificationPreference[]
}) {
  const t = useTranslations('account.notifications')
  const tCommon = useTranslations('common')
  const [preferences, setPreferences] = useState(initial)
  const { dirty, markSaved } = useDirty(preferences)
  const [pending, startTransition] = useTransition()

  if (preferences.length === 0)
    return <EmptyState icon={Bell} title={t('empty')} />

  const toggle = (key: string, channel: Channel, value: boolean) =>
    setPreferences((current) =>
      current.map((p) => (p.key === key ? { ...p, [channel]: value } : p))
    )

  const save = () =>
    startTransition(async () => {
      const result = await updateNotificationsAction(
        Object.fromEntries(
          preferences.map((p) => [
            p.key,
            { mail_enabled: p.mail_enabled, in_app_enabled: p.in_app_enabled },
          ])
        )
      )
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setPreferences(result.data)
      markSaved()
      toast.success(tCommon('saved'))
    })

  const cell = (
    preference: NotificationPreference,
    channel: Channel,
    controllable: boolean,
    label: string
  ) => (
    <div className="flex items-center justify-end gap-2 sm:justify-center">
      <span className="text-xs text-muted-foreground sm:hidden">{label}</span>
      {controllable ? (
        <Switch
          checked={preference[channel]}
          onCheckedChange={(value) => toggle(preference.key, channel, value)}
          aria-label={`${preference.name ?? preference.key}: ${label}`}
        />
      ) : (
        <span className="text-xs text-muted-foreground">
          {preference[channel] ? t('required') : '—'}
        </span>
      )}
    </div>
  )

  return (
    <div className="grid gap-6">
      <div className="divide-y divide-border/60">
        <div className="hidden grid-cols-[1fr_6rem_6rem] gap-4 pb-3 text-xs font-medium uppercase tracking-wide text-muted-foreground sm:grid">
          <span>{t('notification')}</span>
          <span className="text-center">{t('email')}</span>
          <span className="text-center">{t('inApp')}</span>
        </div>
        {preferences.map((preference) => (
          <div
            key={preference.key}
            className="grid grid-cols-2 items-center gap-x-4 gap-y-2 py-3 sm:grid-cols-[1fr_6rem_6rem]"
          >
            <p className="col-span-2 text-sm sm:col-span-1">
              {preference.name ?? preference.key}
            </p>
            {cell(
              preference,
              'mail_enabled',
              preference.mail_controllable,
              t('email')
            )}
            {cell(
              preference,
              'in_app_enabled',
              preference.in_app_controllable,
              t('inApp')
            )}
          </div>
        ))}
      </div>
      <Button
        onClick={save}
        disabled={pending || !dirty}
        className="h-11 rounded-full sm:justify-self-end sm:px-8"
      >
        {pending && <Spinner />}
        {t('save')}
      </Button>
    </div>
  )
}
