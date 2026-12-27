'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminTemplate,
  NotificationStatus,
} from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { BellRing, Mail } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { saveTemplateAction } from '../../config-actions'

const STATUSES: NotificationStatus[] = [
  'force',
  'choice_on',
  'choice_off',
  'never',
]

const list = (value: string) =>
  value
    .split(/[\s,]+/)
    .map((entry) => entry.trim())
    .filter(Boolean)

function Field({
  id,
  label,
  error,
  hint,
  children,
}: {
  id?: string
  label: string
  error?: string
  hint?: string
  children: React.ReactNode
}) {
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {error ? (
        <p className="text-sm text-destructive">{error}</p>
      ) : hint ? (
        <p className="text-xs text-muted-foreground">{hint}</p>
      ) : null}
    </div>
  )
}

export function TemplateForm({
  template,
  canSave,
}: {
  template: AdminTemplate
  canSave: boolean
}) {
  const t = useTranslations('admin.templates')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [values, setValues] = useState({
    enabled: template.enabled,
    edit_preference_message: template.edit_preference_message ?? '',
    subject: template.subject,
    mail_enabled: template.mail_enabled,
    body: template.body,
    cc: template.cc.join(', '),
    bcc: template.bcc.join(', '),
    in_app_enabled: template.in_app_enabled,
    in_app_title: template.in_app_title ?? '',
    in_app_body: template.in_app_body ?? '',
    in_app_url: template.in_app_url ?? '',
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty(values)
  const [saving, start] = useTransition()

  const set = <K extends keyof typeof values>(
    key: K,
    value: (typeof values)[K]
  ) => setValues((current) => ({ ...current, [key]: value }))

  const statusSelect = (key: 'mail_enabled' | 'in_app_enabled') => (
    <Select
      value={values[key]}
      onValueChange={(value) => set(key, value as NotificationStatus)}
    >
      <SelectTrigger id={key} className="h-11 w-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {STATUSES.map((status) => (
          <SelectItem key={status} value={status}>
            {t(`statusLabels.${status}`)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveTemplateAction(template.id, {
        ...values,
        cc: list(values.cc),
        bcc: list(values.bcc),
        in_app_url: values.in_app_url || null,
      })
      if (!result.ok) {
        const mapped: Record<string, string> = {}
        for (const [key, message] of Object.entries(result.fieldErrors))
          mapped[key.replace(/\.\d+$/, '')] = message
        setErrors(mapped)
        toast.error(result.error ?? t('fixErrors'))
        return
      }
      setErrors({})
      markSaved()
      toast.success(result.message)
      router.refresh()
    })
  }

  const inAppOff = values.in_app_enabled === 'never'

  return (
    <form onSubmit={save} className="grid gap-6">
      <fieldset disabled={!canSave} className="grid gap-6">
        <section className="grid gap-5 rounded-2xl border border-border/60 bg-card/60 p-5">
          <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
            <span>
              <span className="block font-medium">{t('enabled')}</span>
              <span className="text-xs text-muted-foreground">
                {t('enabledHint')}
              </span>
            </span>
            <Switch
              checked={values.enabled}
              onCheckedChange={(on) => set('enabled', on)}
            />
          </label>
          <Field
            id="edit_preference_message"
            label={t('preferenceMessage')}
            hint={t('preferenceHint')}
            error={errors.edit_preference_message}
          >
            <Input
              id="edit_preference_message"
              value={values.edit_preference_message}
              onChange={(event) =>
                set('edit_preference_message', event.target.value)
              }
              className="h-11"
            />
          </Field>
        </section>

        <section className="grid gap-5 rounded-2xl border border-border/60 bg-card/60 p-5">
          <h2 className="flex items-center gap-2 font-semibold">
            <Mail className="size-4 text-primary" />
            {t('email')}
          </h2>
          <div className="grid gap-5 sm:grid-cols-[minmax(0,1fr)_14rem]">
            <Field id="subject" label={t('subject')} error={errors.subject}>
              <Input
                id="subject"
                value={values.subject}
                onChange={(event) => set('subject', event.target.value)}
                className="h-11"
                required
              />
            </Field>
            <Field
              id="mail_enabled"
              label={t('sending')}
              error={errors.mail_enabled}
            >
              {statusSelect('mail_enabled')}
            </Field>
          </div>
          <Field
            id="body"
            label={t('body')}
            hint={t('bodyHint')}
            error={errors.body}
          >
            <Textarea
              id="body"
              value={values.body}
              onChange={(event) => set('body', event.target.value)}
              rows={14}
              className="font-mono text-xs"
              required
            />
          </Field>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field
              id="cc"
              label={t('cc')}
              hint={t('listHint')}
              error={errors.cc}
            >
              <Input
                id="cc"
                value={values.cc}
                onChange={(event) => set('cc', event.target.value)}
                className="h-11"
              />
            </Field>
            <Field
              id="bcc"
              label={t('bcc')}
              hint={t('listHint')}
              error={errors.bcc}
            >
              <Input
                id="bcc"
                value={values.bcc}
                onChange={(event) => set('bcc', event.target.value)}
                className="h-11"
              />
            </Field>
          </div>
        </section>

        <section className="grid gap-5 rounded-2xl border border-border/60 bg-card/60 p-5">
          <h2 className="flex items-center gap-2 font-semibold">
            <BellRing className="size-4 text-primary" />
            {t('inApp')}
          </h2>
          <div className="grid gap-5 sm:grid-cols-[minmax(0,1fr)_14rem]">
            <Field
              id="in_app_title"
              label={t('inAppTitle')}
              error={errors.in_app_title}
            >
              <Input
                id="in_app_title"
                value={values.in_app_title}
                onChange={(event) => set('in_app_title', event.target.value)}
                className="h-11"
                disabled={inAppOff}
              />
            </Field>
            <Field
              id="in_app_enabled"
              label={t('sending')}
              error={errors.in_app_enabled}
            >
              {statusSelect('in_app_enabled')}
            </Field>
          </div>
          <Field
            id="in_app_body"
            label={t('inAppBody')}
            error={errors.in_app_body}
          >
            <Input
              id="in_app_body"
              value={values.in_app_body}
              onChange={(event) => set('in_app_body', event.target.value)}
              className="h-11"
              disabled={inAppOff}
            />
          </Field>
          <Field
            id="in_app_url"
            label={t('inAppUrl')}
            hint={t('urlHint')}
            error={errors.in_app_url}
          >
            <Input
              id="in_app_url"
              value={values.in_app_url}
              onChange={(event) => set('in_app_url', event.target.value)}
              className="h-11 font-mono text-xs"
              disabled={inAppOff}
            />
          </Field>
        </section>
      </fieldset>

      {canSave ? (
        <Button
          type="submit"
          className="h-11 rounded-full sm:justify-self-end sm:px-8"
          disabled={saving || !dirty}
        >
          {saving && <Spinner />}
          {tCommon('save')}
        </Button>
      ) : (
        <p className="text-sm text-muted-foreground">
          {tCommon('noPermission')}
        </p>
      )}
    </form>
  )
}
