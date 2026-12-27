'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminCustomProperty,
  CustomPropertyType,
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
import { Pencil, Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { saveCustomPropertyAction } from '../system-actions'

const TYPES: CustomPropertyType[] = [
  'string',
  'text',
  'number',
  'select',
  'radio',
  'checkbox',
  'date',
]

const toKey = (value: string) =>
  value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')

function initial(property: AdminCustomProperty | null) {
  return {
    name: property?.name ?? '',
    key: property?.key ?? '',
    type: property?.type ?? ('string' as CustomPropertyType),
    description: property?.description ?? '',
    choices: property?.allowed_values.join('\n') ?? '',
    validation: property?.validation ?? '',
    non_editable: property?.non_editable ?? false,
    required: property?.required ?? false,
    show_on_invoice: property?.show_on_invoice ?? false,
  }
}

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
    <div className="grid content-start gap-2">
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

export function PropertyDialog({
  property,
}: {
  property: AdminCustomProperty | null
}) {
  const t = useTranslations('admin.customProperties')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [values, setValues] = useState(() => initial(property))
  const [keyTouched, setKeyTouched] = useState(!!property)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty(values)
  const [pending, start] = useTransition()

  const set = <K extends keyof typeof values>(
    key: K,
    value: (typeof values)[K]
  ) => setValues((current) => ({ ...current, [key]: value }))

  const hasChoices = values.type === 'select' || values.type === 'radio'

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveCustomPropertyAction(property?.id ?? null, {
        name: values.name.trim(),
        key: values.key.trim(),
        model: 'user',
        type: values.type,
        description: values.description.trim(),
        allowed_values: hasChoices
          ? values.choices
              .split('\n')
              .map((choice) => choice.trim())
              .filter(Boolean)
          : [],
        validation: values.validation.trim(),
        non_editable: values.non_editable,
        required: values.required,
        show_on_invoice: values.show_on_invoice,
      })
      if (!result.ok) {
        const mapped: Record<string, string> = {}
        for (const [key, message] of Object.entries(result.fieldErrors))
          mapped[key.replace(/\.\d+$/, '')] = message
        setErrors(mapped)
        if (result.error) toast.error(result.error)
        return
      }
      setErrors({})
      toast.success(result.message)
      setOpen(false)
      if (property) markSaved()
      else {
        setValues(initial(null))
        setKeyTouched(false)
      }
      router.refresh()
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {property ? (
          <Button
            variant="ghost"
            size="icon"
            className="size-8 rounded-full text-muted-foreground"
            aria-label={tCommon('edit')}
          >
            <Pencil className="size-4" />
          </Button>
        ) : (
          <Button className="rounded-full">
            <Plus className="size-4" />
            {t('new')}
          </Button>
        )}
      </DialogTrigger>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {property ? t('editTitle', { name: property.name }) : t('new')}
          </DialogTitle>
          <DialogDescription>{t('dialogHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id="cp-name" label={t('name')} error={errors.name}>
              <Input
                id="cp-name"
                value={values.name}
                onChange={(event) => {
                  set('name', event.target.value)
                  if (!keyTouched) set('key', toKey(event.target.value))
                }}
                className="h-11"
                required
              />
            </Field>
            <Field
              id="cp-key"
              label={t('key')}
              hint={t('keyHint')}
              error={errors.key}
            >
              <Input
                id="cp-key"
                value={values.key}
                onChange={(event) => {
                  set('key', toKey(event.target.value) || event.target.value)
                  setKeyTouched(true)
                }}
                className="h-11 font-mono text-sm"
                required
              />
            </Field>
          </div>
          <Field id="cp-type" label={t('type')} error={errors.type}>
            <Select
              value={values.type}
              onValueChange={(value) =>
                set('type', value as CustomPropertyType)
              }
            >
              <SelectTrigger id="cp-type" className="h-11 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {TYPES.map((type) => (
                  <SelectItem key={type} value={type}>
                    {t(`types.${type}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          {hasChoices && (
            <Field
              id="cp-choices"
              label={t('choices')}
              hint={t('choicesHint')}
              error={errors.allowed_values}
            >
              <Textarea
                id="cp-choices"
                value={values.choices}
                onChange={(event) => set('choices', event.target.value)}
                rows={4}
              />
            </Field>
          )}
          <Field
            id="cp-description"
            label={t('description')}
            hint={t('descriptionHint')}
            error={errors.description}
          >
            <Input
              id="cp-description"
              value={values.description}
              maxLength={255}
              onChange={(event) => set('description', event.target.value)}
              className="h-11"
            />
          </Field>
          <Field
            id="cp-validation"
            label={t('validation')}
            hint={t('validationHint')}
            error={errors.validation}
          >
            <Input
              id="cp-validation"
              value={values.validation}
              placeholder="max:64"
              onChange={(event) => set('validation', event.target.value)}
              className="h-11 font-mono text-sm"
            />
          </Field>
          <div className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60">
            {(['required', 'non_editable', 'show_on_invoice'] as const).map(
              (flag) => (
                <label
                  key={flag}
                  className="flex items-center justify-between gap-4 px-4 py-3 text-sm"
                >
                  <span>
                    <span className="block font-medium">
                      {t(`flags.${flag}`)}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {t(`flagHints.${flag}`)}
                    </span>
                  </span>
                  <Switch
                    checked={values[flag]}
                    onCheckedChange={(on) => set(flag, on)}
                  />
                </label>
              )
            )}
          </div>
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending || (!!property && !dirty)}
          >
            {pending && <Spinner />}
            {property ? tCommon('save') : t('create')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
