'use client'

import { useRef, useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminExtensionField,
  ExtensionFieldValue,
  ExtensionKind,
} from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { PlugZap } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import {
  extensionSchemaAction,
  saveExtensionAction,
  testExtensionAction,
} from '../../config-actions'
import { ExtensionField } from './extension-field'

type Values = Record<string, ExtensionFieldValue>

const initialValues = (fields: AdminExtensionField[], previous: Values = {}) =>
  Object.fromEntries(
    fields
      .filter(
        (field) => !['placeholder', 'unsupported', 'error'].includes(field.type)
      )
      .map((field) => [
        field.name,
        field.name in previous
          ? previous[field.name]
          : field.secret
            ? ''
            : (field.value ?? null),
      ])
  )

export function ExtensionForm({
  type,
  extension,
  id,
  name: initialName,
  enabled: initialEnabled,
  fields: initialFields,
  testable,
  canSave,
  basePath,
}: {
  type: ExtensionKind
  extension: string
  id: number | null
  name: string
  enabled: boolean
  fields: AdminExtensionField[]
  testable: boolean
  canSave: boolean
  basePath: string
}) {
  const t = useTranslations('admin.extensions')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [fields, setFields] = useState(initialFields)
  const [values, setValues] = useState<Values>(() =>
    initialValues(initialFields)
  )
  const [name, setName] = useState(initialName)
  const [enabled, setEnabled] = useState(initialEnabled)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({ name, enabled, values })
  const [saving, startSaving] = useTransition()
  const [testing, startTesting] = useTransition()
  const [refreshing, setRefreshing] = useState(false)
  const refreshTimer = useRef<ReturnType<typeof setTimeout> | null>(null)

  const refresh = (next: Values) => {
    if (refreshTimer.current) clearTimeout(refreshTimer.current)
    refreshTimer.current = setTimeout(async () => {
      setRefreshing(true)
      const result = await extensionSchemaAction(type, extension, id, next)
      setRefreshing(false)
      if (!result.ok) return toast.error(result.error)
      setFields(result.data)
      setValues((current) => initialValues(result.data, current))
    }, 400)
  }

  const change = (field: AdminExtensionField, value: ExtensionFieldValue) => {
    const next = { ...values, [field.name]: value }
    setValues(next)
    setErrors(({ [field.name]: _, ...rest }) => rest)
    if (field.live) refresh(next)
  }

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    startSaving(async () => {
      const result = await saveExtensionAction(type, id, {
        ...(id ? { enabled } : { extension }),
        name: name.trim(),
        settings: values,
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        toast.error(result.error ?? t('fixErrors'))
        return
      }
      setErrors({})
      toast.success(result.message)
      if (!id) {
        router.push(`${basePath}/${result.id}`)
        return
      }
      const fresh = await extensionSchemaAction(type, extension, id, {})
      if (fresh.ok) {
        setFields(fresh.data)
        setValues(initialValues(fresh.data))
      }
      markSaved()
      router.refresh()
    })
  }

  const test = () =>
    startTesting(async () => {
      if (!id) return
      const result = await testExtensionAction(type, id, values)
      if (!result.ok) return void toast.error(result.error)
      if (result.data.ok) toast.success(result.data.message)
      else toast.error(t('testFailed', { message: result.data.message }))
    })

  const settings = fields

  return (
    <form onSubmit={save} className="grid gap-8">
      <fieldset disabled={!canSave} className="grid gap-8 disabled:opacity-70">
        <section className="grid gap-5 sm:grid-cols-2">
          <div className="grid gap-2">
            <Label htmlFor="extension-name">
              {t('name')}
              <span className="text-destructive"> *</span>
            </Label>
            <Input
              id="extension-name"
              value={name}
              onChange={(event) => {
                setName(event.target.value)
                setErrors(({ name: _, ...rest }) => rest)
              }}
              className="h-11"
              required
              maxLength={255}
              aria-invalid={errors.name ? true : undefined}
            />
            {errors.name ? (
              <p className="text-sm text-destructive">{errors.name}</p>
            ) : (
              <p className="text-xs text-muted-foreground">
                {t(`nameHint.${type}`)}
              </p>
            )}
            {errors.extension && (
              <p className="text-sm text-destructive">{errors.extension}</p>
            )}
          </div>
          {id && (
            <div className="flex items-start justify-between gap-4 rounded-xl border border-border/60 px-4 py-3">
              <div className="space-y-1">
                <Label htmlFor="extension-enabled">{t('enabled')}</Label>
                <p className="text-xs text-muted-foreground">
                  {t(`enabledHint.${type}`)}
                </p>
              </div>
              <Switch
                id="extension-enabled"
                checked={enabled}
                onCheckedChange={setEnabled}
              />
            </div>
          )}
        </section>

        <section className="grid gap-4">
          <div className="flex items-center justify-between gap-3">
            <h3 className="text-sm font-semibold">{t('settings')}</h3>
            {refreshing && (
              <span className="flex items-center gap-2 text-xs text-muted-foreground">
                <Spinner className="size-3" />
                {t('refreshing')}
              </span>
            )}
          </div>
          {settings.length === 0 ? (
            <p className="rounded-xl border border-dashed border-border/80 px-6 py-8 text-center text-sm text-muted-foreground">
              {t('noSettings')}
            </p>
          ) : (
            <div className="grid gap-5 sm:grid-cols-2">
              {settings.map((field) => (
                <ExtensionField
                  key={field.name}
                  field={field}
                  value={values[field.name]}
                  error={errors[field.name]}
                  onChange={(value) => change(field, value)}
                />
              ))}
            </div>
          )}
        </section>
      </fieldset>

      {canSave ? (
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          {testable && id && (
            <Button
              type="button"
              variant="outline"
              className="h-11 rounded-full sm:px-6"
              onClick={test}
              disabled={testing}
            >
              {testing ? <Spinner /> : <PlugZap className="size-4" />}
              {t('test')}
            </Button>
          )}
          <Button
            type="submit"
            className="h-11 rounded-full sm:px-8"
            disabled={saving || refreshing || (!!id && !dirty)}
          >
            {saving && <Spinner />}
            {id ? tCommon('save') : t(`create.${type}`)}
          </Button>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">
          {tCommon('noPermission')}
        </p>
      )}
    </form>
  )
}
