'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type {
  AdminExtensionField,
  AdminSettingsGroup,
  ExtensionFieldValue,
} from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { ChevronDown, Code2, Mail } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { saveSettingsAction, sendTestEmailAction } from '../config-actions'
import { ExtensionField } from '../extensions/_components/extension-field'

type Values = Record<string, ExtensionFieldValue>

const editable = (field: AdminExtensionField) =>
  !['placeholder', 'unsupported', 'error'].includes(field.type)

const valuesOf = (fields: AdminExtensionField[]): Values =>
  Object.fromEntries(
    fields
      .filter(editable)
      .map((field) => [field.name, field.secret ? '' : (field.value ?? null)])
  )

const isCode = (field: AdminExtensionField) => {
  if (field.type !== 'textarea') return false
  const text = typeof field.value === 'string' ? field.value : ''
  return /<[a-z!/]|\{\{|[{};]\s*$/im.test(text) || text.split('\n').length > 8
}

const isWide = (field: AdminExtensionField) =>
  field.type === 'textarea' ||
  field.type === 'tags' ||
  (field.type === 'select' && !!field.multiple)

const kindOf = (field: AdminExtensionField) =>
  field.type === 'checkbox'
    ? 'toggle'
    : isCode(field)
      ? 'code'
      : ['placeholder', 'error', 'unsupported'].includes(field.type)
        ? 'note'
        : 'field'

function TestEmail({ email }: { email: string }) {
  const t = useTranslations('admin.settings')
  const [open, setOpen] = useState(false)
  const [recipient, setRecipient] = useState(email)
  const [sending, startSending] = useTransition()

  const send = (event: React.FormEvent) => {
    event.preventDefault()
    startSending(async () => {
      const result = await sendTestEmailAction(recipient)
      if (!result.ok) return void toast.error(result.error)
      if (result.data.ok) {
        toast.success(result.data.message)
        setOpen(false)
      } else toast.error(t('testFailed', { message: result.data.message }))
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button type="button" variant="outline" className="h-10 rounded-full">
          <Mail className="size-4" />
          {t('testEmail')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t('testEmail')}</DialogTitle>
          <DialogDescription>{t('testEmailHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={send} className="grid gap-4">
          <div className="grid gap-2">
            <Label htmlFor="test-recipient">{t('recipient')}</Label>
            <Input
              id="test-recipient"
              type="email"
              value={recipient}
              onChange={(event) => setRecipient(event.target.value)}
              className="h-11"
              required
            />
          </div>
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={sending}
          >
            {sending && <Spinner />}
            {t('send')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function CodeField({
  field,
  value,
  error,
  onChange,
}: {
  field: AdminExtensionField
  value: ExtensionFieldValue | undefined
  error?: string
  onChange: (value: string) => void
}) {
  const t = useTranslations('admin.settings')
  const [open, setOpen] = useState(false)
  const text = typeof value === 'string' ? value : ''
  const lines = text ? text.split('\n').length : 0
  const expanded = open || !!error
  const id = `setting-${field.name}`

  return (
    <div
      className={cn(
        'overflow-hidden rounded-xl border bg-background/40',
        error ? 'border-destructive/60' : 'border-border/60'
      )}
    >
      <button
        type="button"
        onClick={() => setOpen(!expanded)}
        aria-expanded={expanded}
        aria-controls={id}
        className="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors hover:bg-muted/40"
      >
        <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
          <Code2 className="size-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-sm font-medium">
            {field.label}
            {field.required && <span className="text-destructive"> *</span>}
          </span>
          <span className="block truncate text-xs text-muted-foreground">
            {lines ? t('lines', { count: lines }) : t('emptyCode')}
          </span>
        </span>
        <span className="hidden text-xs text-muted-foreground sm:inline">
          {expanded ? t('collapse') : t('edit')}
        </span>
        <ChevronDown
          className={cn(
            'size-4 shrink-0 text-muted-foreground transition-transform',
            expanded && 'rotate-180'
          )}
        />
      </button>
      {expanded && (
        <div className="grid gap-2 border-t border-border/60 p-3">
          <Textarea
            id={id}
            value={text}
            onChange={(event) => onChange(event.target.value)}
            spellCheck={false}
            wrap="off"
            rows={16}
            className="max-h-[32rem] min-h-48 resize-y overflow-auto whitespace-pre font-mono text-xs leading-relaxed"
            aria-invalid={error ? true : undefined}
          />
          {error ? (
            <p className="text-sm text-destructive">{error}</p>
          ) : (
            field.description && (
              <p className="text-xs text-muted-foreground">
                {field.description}
              </p>
            )
          )}
        </div>
      )}
    </div>
  )
}

export function SettingsForm({
  group,
  canUpdate,
  email,
}: {
  group: AdminSettingsGroup
  canUpdate: boolean
  email: string
}) {
  const t = useTranslations('admin.settings')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [fields, setFields] = useState(group.fields)
  const [initial, setInitial] = useState<Values>(() => valuesOf(group.fields))
  const [values, setValues] = useState<Values>(initial)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [saving, startSaving] = useTransition()

  const dirty = JSON.stringify(values) !== JSON.stringify(initial)

  const change = (name: string) => (value: ExtensionFieldValue) => {
    setValues((current) => ({ ...current, [name]: value }))
    setErrors(({ [name]: _, ...rest }) => rest)
  }

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    startSaving(async () => {
      const result = await saveSettingsAction(group.key, values)
      if (!result.ok) {
        setErrors(result.fieldErrors)
        toast.error(result.error ?? t('fixErrors'))
        return
      }
      const fresh = result.data.groups.find((entry) => entry.key === group.key)
      if (fresh) {
        const next = valuesOf(fresh.fields)
        setFields(fresh.fields)
        setValues(next)
        setInitial(next)
      }
      setErrors({})
      toast.success(result.message)
      router.refresh()
    })
  }

  const byKind = (kind: ReturnType<typeof kindOf>) =>
    fields.filter((field) => kindOf(field) === kind)
  const notes = byKind('note')
  const toggles = byKind('toggle')
  const regular = byKind('field')
  const code = byKind('code')

  return (
    <form onSubmit={save} className="@container grid gap-6">
      <fieldset
        disabled={!canUpdate}
        className="grid gap-6 disabled:opacity-80"
      >
        {notes.length > 0 && (
          <div className="grid gap-3">
            {notes.map((field) => (
              <ExtensionField
                key={field.name}
                field={field}
                value={values[field.name]}
                onChange={change(field.name)}
              />
            ))}
          </div>
        )}

        {toggles.length > 0 && (
          <div className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-background/40">
            {toggles.map((field) => (
              <ExtensionField
                key={field.name}
                field={field}
                value={values[field.name]}
                error={errors[field.name]}
                onChange={change(field.name)}
                bare
              />
            ))}
          </div>
        )}

        {regular.length > 0 && (
          <div className="grid gap-5 @2xl:grid-cols-2">
            {regular.map((field) => (
              <div
                key={field.name}
                className={cn('min-w-0', isWide(field) && '@2xl:col-span-2')}
              >
                <ExtensionField
                  field={field}
                  value={values[field.name]}
                  error={errors[field.name]}
                  onChange={change(field.name)}
                />
              </div>
            ))}
          </div>
        )}

        {code.length > 0 && (
          <div className="grid gap-3">
            <div>
              <h3 className="text-sm font-semibold">{t('advanced')}</h3>
              <p className="text-xs text-muted-foreground">
                {t('advancedHint')}
              </p>
            </div>
            {code.map((field) => (
              <CodeField
                key={field.name}
                field={field}
                value={values[field.name]}
                error={errors[field.name]}
                onChange={change(field.name)}
              />
            ))}
          </div>
        )}
      </fieldset>

      {canUpdate ? (
        <div className="sticky bottom-0 z-10 -mx-4 -mb-4 flex flex-col-reverse gap-2 border-t border-border/60 bg-card/95 px-4 py-3 backdrop-blur sm:-mx-6 sm:-mb-6 sm:flex-row sm:items-center sm:px-6">
          <p
            className={cn(
              'text-xs sm:mr-auto',
              dirty
                ? 'text-amber-600 dark:text-amber-400'
                : 'text-muted-foreground'
            )}
          >
            {dirty ? t('unsaved') : t('allSaved')}
          </p>
          {group.key === 'mail' && <TestEmail email={email} />}
          <Button
            type="submit"
            className="h-10 rounded-full sm:px-8"
            disabled={saving || !dirty}
          >
            {saving && <Spinner />}
            {tCommon('save')}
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
