'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminFreeTrial,
  AdminFreeTrialOptions,
  TrialDurationUnit,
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

import { saveFreeTrialAction } from '../content-actions'
import { slugify } from '../knowledgebase/kb-utils'

const UNITS: TrialDurationUnit[] = ['minute', 'hour', 'day']

function initial(trial: AdminFreeTrial | null) {
  return {
    name: trial?.name ?? '',
    slug: trial?.slug ?? '',
    description: trial?.description ?? '',
    product_id: trial?.product ? String(trial.product.id) : '',
    plan_id: trial?.plan ? String(trial.plan.id) : '',
    duration: String(trial?.duration ?? 7),
    duration_unit: trial?.duration_unit ?? ('day' as TrialDurationUnit),
    limit_per_user: String(trial?.limit_per_user ?? 1),
    stock: trial?.stock?.toString() ?? '',
    enabled: trial?.enabled ?? true,
    show_to_guests: trial?.show_to_guests ?? false,
    activation_method: trial?.activation_method ?? 'immediate',
    sort: trial?.sort?.toString() ?? '',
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

export function TrialDialog({
  trial,
  options,
}: {
  trial: AdminFreeTrial | null
  options: AdminFreeTrialOptions
}) {
  const t = useTranslations('admin.freeTrials')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [values, setValues] = useState(() => initial(trial))
  const [slugTouched, setSlugTouched] = useState(!!trial)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty(values)
  const [pending, start] = useTransition()

  const set = <K extends keyof typeof values>(
    key: K,
    value: (typeof values)[K]
  ) => setValues((current) => ({ ...current, [key]: value }))

  const product = options.products.find(
    (entry) => String(entry.id) === values.product_id
  )
  const number = (value: string) => (value === '' ? null : Number(value))

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveFreeTrialAction(trial?.id ?? null, {
        ...values,
        name: values.name.trim(),
        slug: values.slug.trim(),
        product_id: number(values.product_id),
        plan_id: number(values.plan_id),
        duration: Number(values.duration),
        limit_per_user: Number(values.limit_per_user),
        stock: number(values.stock),
        sort: number(values.sort),
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      markSaved()
      toast.success(result.message)
      setErrors({})
      if (!trial) {
        setValues(initial(null))
        setSlugTouched(false)
      }
      setOpen(false)
      router.refresh()
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {trial ? (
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
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {trial ? t('editTitle', { name: trial.name }) : t('new')}
          </DialogTitle>
          <DialogDescription>{t('dialogHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id="trial-name" label={t('name')} error={errors.name}>
              <Input
                id="trial-name"
                value={values.name}
                onChange={(event) => {
                  set('name', event.target.value)
                  if (!slugTouched) set('slug', slugify(event.target.value))
                }}
                className="h-11"
                required
              />
            </Field>
            <Field
              id="trial-slug"
              label={t('slug')}
              hint={t('slugHint')}
              error={errors.slug}
            >
              <Input
                id="trial-slug"
                value={values.slug}
                onChange={(event) => {
                  set('slug', slugify(event.target.value) || event.target.value)
                  setSlugTouched(true)
                }}
                className="h-11 font-mono"
              />
            </Field>
          </div>
          <Field
            id="trial-description"
            label={t('description')}
            error={errors.description}
          >
            <Textarea
              id="trial-description"
              value={values.description}
              onChange={(event) => set('description', event.target.value)}
              rows={2}
            />
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              id="trial-product"
              label={t('product')}
              error={errors.product_id}
            >
              <Select
                value={values.product_id}
                onValueChange={(value) =>
                  setValues((current) => ({
                    ...current,
                    product_id: value,
                    plan_id: '',
                  }))
                }
              >
                <SelectTrigger id="trial-product" className="h-11 w-full">
                  <SelectValue placeholder={t('pickProduct')} />
                </SelectTrigger>
                <SelectContent>
                  {options.products.map((entry) => (
                    <SelectItem key={entry.id} value={String(entry.id)}>
                      {entry.category
                        ? `${entry.category} › ${entry.name}`
                        : entry.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Field id="trial-plan" label={t('plan')} error={errors.plan_id}>
              <Select
                value={values.plan_id}
                onValueChange={(value) => set('plan_id', value)}
                disabled={!product}
              >
                <SelectTrigger id="trial-plan" className="h-11 w-full">
                  <SelectValue placeholder={t('pickPlan')} />
                </SelectTrigger>
                <SelectContent>
                  {product?.plans.map((plan) => (
                    <SelectItem key={plan.id} value={String(plan.id)}>
                      {plan.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          </div>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field
              id="trial-duration"
              label={t('duration')}
              error={errors.duration}
            >
              <div className="flex gap-2">
                <Input
                  id="trial-duration"
                  type="number"
                  min={1}
                  value={values.duration}
                  onChange={(event) => set('duration', event.target.value)}
                  className="h-11 w-20"
                  required
                />
                <Select
                  value={values.duration_unit}
                  onValueChange={(value) =>
                    set('duration_unit', value as TrialDurationUnit)
                  }
                >
                  <SelectTrigger className="h-11 min-w-0 flex-1">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {UNITS.map((unit) => (
                      <SelectItem key={unit} value={unit}>
                        {t(`units.${unit}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </Field>
            <Field
              id="trial-limit"
              label={t('limitPerUser')}
              error={errors.limit_per_user}
            >
              <Input
                id="trial-limit"
                type="number"
                min={1}
                value={values.limit_per_user}
                onChange={(event) => set('limit_per_user', event.target.value)}
                className="h-11"
                required
              />
            </Field>
            <Field
              id="trial-stock"
              label={t('stock')}
              hint={t('stockHint')}
              error={errors.stock}
            >
              <Input
                id="trial-stock"
                type="number"
                min={0}
                value={values.stock}
                onChange={(event) => set('stock', event.target.value)}
                className="h-11"
              />
            </Field>
          </div>
          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_6rem]">
            <Field
              id="trial-activation"
              label={t('activation')}
              error={errors.activation_method}
            >
              <Select
                value={values.activation_method}
                onValueChange={(value) =>
                  set('activation_method', value as 'immediate' | 'manual')
                }
              >
                <SelectTrigger id="trial-activation" className="h-11 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="immediate">{t('immediate')}</SelectItem>
                  <SelectItem value="manual">{t('manual')}</SelectItem>
                </SelectContent>
              </Select>
            </Field>
            <Field id="trial-sort" label={t('sort')} error={errors.sort}>
              <Input
                id="trial-sort"
                type="number"
                min={0}
                max={255}
                value={values.sort}
                onChange={(event) => set('sort', event.target.value)}
                className="h-11"
              />
            </Field>
          </div>
          <div className="grid gap-2 sm:grid-cols-2">
            <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
              <span className="font-medium">{t('enabled')}</span>
              <Switch
                checked={values.enabled}
                onCheckedChange={(on) => set('enabled', on)}
              />
            </label>
            <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
              <span className="font-medium">{t('showToGuests')}</span>
              <Switch
                checked={values.show_to_guests}
                onCheckedChange={(on) => set('show_to_guests', on)}
              />
            </label>
          </div>
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending || (!!trial && !dirty)}
          >
            {pending && <Spinner />}
            {trial ? tCommon('save') : t('create')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
