'use client'

import { useMemo, useRef, useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminConfigOption,
  AdminConfigOptionDetail,
  AdminConfigOptionOptions,
} from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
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
import { ArrowDown, ArrowUp, Lock, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import {
  type ConfigOptionPayload,
  saveConfigOptionAction,
} from '../config-actions'
import { type EditablePlan, PlanEditor } from '../products/_editor/plan-editor'

type OptionType = AdminConfigOption['type']
const TYPES: OptionType[] = [
  'select',
  'radio',
  'slider',
  'checkbox',
  'text',
  'number',
]
const WITH_CHOICES: OptionType[] = ['select', 'radio', 'slider', 'checkbox']

type Choice = {
  key: string
  id?: number | null
  name: string
  env_variable: string
  services_count: number
  plans: EditablePlan[]
}

function scoped(errors: Record<string, string>, prefix: string) {
  return Object.fromEntries(
    Object.entries(errors)
      .filter(([key]) => key.startsWith(prefix))
      .map(([key, value]) => [key.slice(prefix.length), value])
  )
}

export function ConfigOptionEditor({
  option,
  options,
  canSave,
}: {
  option: AdminConfigOptionDetail | null
  options: AdminConfigOptionOptions
  canSave: boolean
}) {
  const t = useTranslations('admin.configOptions')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const counter = useRef(0)
  const nextKey = () => `choice-${++counter.current}`

  const planTemplate = (key: string): EditablePlan => ({
    key,
    name: t('monthly'),
    type: 'recurring',
    billing_period: 1,
    billing_unit: 'month',
    prices: [
      { currency_code: options.default_currency, price: '0', setup_fee: null },
    ],
  })
  const defaultPlan = () => planTemplate(nextKey())

  const [name, setName] = useState(option?.name ?? '')
  const [description, setDescription] = useState(option?.description ?? '')
  const [env, setEnv] = useState(option?.env_variable ?? '')
  const [type, setType] = useState<OptionType>(option?.type ?? 'select')
  const [hidden, setHidden] = useState(option?.hidden ?? false)
  const [upgradable, setUpgradable] = useState(option?.upgradable ?? false)
  const [products, setProducts] = useState(
    () => new Set(option?.product_ids ?? [])
  )
  const [filter, setFilter] = useState('')
  const [choices, setChoices] = useState<Choice[]>(() =>
    option?.children.length
      ? option.children.map((child) => ({
          ...child,
          key: `choice-${child.id}`,
          plans: child.plans.map((plan) => ({
            ...plan,
            key: `plan-${plan.id}`,
          })),
        }))
      : [
          {
            key: 'choice-new',
            name: '',
            env_variable: '',
            services_count: 0,
            plans: [planTemplate('plan-new')],
          },
        ]
  )
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({
    name,
    description,
    env,
    type,
    hidden,
    upgradable,
    products,
    choices: choices.map(({ key: _, plans, ...choice }) => ({
      ...choice,
      plans: plans.map(({ key: __, ...plan }) => plan),
    })),
  })
  const [saving, start] = useTransition()

  const visibleProducts = useMemo(() => {
    const needle = filter.trim().toLowerCase()
    return options.products.filter(
      (product) =>
        !needle ||
        `${product.name} ${product.category ?? ''}`
          .toLowerCase()
          .includes(needle)
    )
  }, [filter, options.products])

  const withChoices = WITH_CHOICES.includes(type)
  const updateChoice = (index: number, patch: Partial<Choice>) =>
    setChoices((current) =>
      current.map((choice, i) =>
        i === index ? { ...choice, ...patch } : choice
      )
    )

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    const payload: ConfigOptionPayload = {
      name: name.trim(),
      description,
      env_variable: env.trim(),
      type,
      hidden,
      upgradable,
      product_ids: [...products],
      children: withChoices
        ? choices.map(({ id, name: choiceName, env_variable, plans }) => ({
            id,
            name: choiceName.trim(),
            env_variable: env_variable.trim(),
            plans: plans.map(({ key: _, services_count: __, ...plan }) => plan),
          }))
        : [],
    }
    start(async () => {
      const result = await saveConfigOptionAction(option?.id ?? null, payload)
      if (!result.ok) {
        setErrors(result.fieldErrors)
        toast.error(result.error ?? t('fixErrors'))
        return
      }
      setErrors({})
      markSaved()
      toast.success(result.message)
      if (!option) router.push(`/admin/config-options/${result.data.id}`)
      else router.refresh()
    })
  }

  return (
    <form onSubmit={save} className="grid gap-6">
      <fieldset disabled={!canSave} className="grid min-w-0 gap-6">
        <section className="grid gap-5 rounded-2xl border border-border/60 bg-card/60 p-5 sm:grid-cols-2">
          <div className="grid gap-2">
            <Label htmlFor="option-name">{t('name')}</Label>
            <Input
              id="option-name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              className="h-11"
              required
            />
            {errors.name && (
              <p className="text-sm text-destructive">{errors.name}</p>
            )}
          </div>
          <div className="grid gap-2">
            <Label htmlFor="option-env">{t('envVariable')}</Label>
            <Input
              id="option-env"
              value={env}
              onChange={(event) => setEnv(event.target.value)}
              className="h-11 font-mono"
              placeholder="MEMORY"
            />
            <p className="text-xs text-muted-foreground">{t('envHint')}</p>
          </div>
          <div className="grid gap-2 sm:col-span-2">
            <Label htmlFor="option-description">{t('description')}</Label>
            <Input
              id="option-description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              className="h-11"
              maxLength={255}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="option-type">{t('type')}</Label>
            <Select
              value={type}
              onValueChange={(value) => setType(value as OptionType)}
            >
              <SelectTrigger id="option-type" className="h-11 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {TYPES.map((value) => (
                  <SelectItem key={value} value={value}>
                    {t(`types.${value}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <p className="text-xs text-muted-foreground">
              {t(`typeHints.${type}`)}
            </p>
          </div>
          <div className="grid content-start gap-3">
            <label className="flex items-center justify-between gap-3 rounded-xl border border-border/60 px-4 py-2.5 text-sm">
              {t('hidden')}
              <Switch checked={hidden} onCheckedChange={setHidden} />
            </label>
            <label className="flex items-center justify-between gap-3 rounded-xl border border-border/60 px-4 py-2.5 text-sm">
              {t('upgradable')}
              <Switch checked={upgradable} onCheckedChange={setUpgradable} />
            </label>
          </div>
        </section>

        {withChoices && (
          <section className="grid gap-4">
            <div>
              <h2 className="font-semibold">{t('choices')}</h2>
              <p className="text-xs text-muted-foreground">
                {t('choicesHint')}
              </p>
            </div>
            {errors.children && (
              <p className="text-sm text-destructive">{errors.children}</p>
            )}
            {choices.map((choice, index) => {
              const locked = choice.services_count > 0
              return (
                <div
                  key={choice.key}
                  className="rounded-2xl border border-border/60 bg-card/60"
                >
                  <div className="flex flex-wrap items-center gap-2 border-b border-border/60 px-4 py-2.5">
                    <span className="min-w-0 flex-1 truncate text-sm font-medium">
                      {choice.name || t('untitledChoice')}
                    </span>
                    {locked && (
                      <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                        <Lock className="size-3" />
                        {t('inUse', { count: choice.services_count })}
                      </span>
                    )}
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="size-8"
                      disabled={index === 0}
                      onClick={() =>
                        setChoices((current) => {
                          const next = [...current]
                          ;[next[index - 1], next[index]] = [
                            next[index],
                            next[index - 1],
                          ]
                          return next
                        })
                      }
                      aria-label={t('moveUp')}
                    >
                      <ArrowUp className="size-4" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="size-8"
                      disabled={index === choices.length - 1}
                      onClick={() =>
                        setChoices((current) => {
                          const next = [...current]
                          ;[next[index + 1], next[index]] = [
                            next[index],
                            next[index + 1],
                          ]
                          return next
                        })
                      }
                      aria-label={t('moveDown')}
                    >
                      <ArrowDown className="size-4" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="size-8 text-muted-foreground hover:text-destructive"
                      disabled={locked || choices.length === 1}
                      title={locked ? t('cannotRemove') : undefined}
                      onClick={() =>
                        setChoices((current) =>
                          current.filter((_, i) => i !== index)
                        )
                      }
                      aria-label={t('removeChoice')}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </div>
                  <div className="grid gap-4 p-4">
                    <div className="grid gap-4 sm:grid-cols-2">
                      <div className="grid gap-1.5">
                        <Label htmlFor={`${choice.key}-name`}>
                          {t('choiceName')}
                        </Label>
                        <Input
                          id={`${choice.key}-name`}
                          value={choice.name}
                          onChange={(event) =>
                            updateChoice(index, { name: event.target.value })
                          }
                          className="h-10"
                          placeholder="8 GB"
                        />
                        {errors[`children.${index}.name`] && (
                          <p className="text-xs text-destructive">
                            {errors[`children.${index}.name`]}
                          </p>
                        )}
                      </div>
                      <div className="grid gap-1.5">
                        <Label htmlFor={`${choice.key}-env`}>
                          {t('choiceValue')}
                        </Label>
                        <Input
                          id={`${choice.key}-env`}
                          value={choice.env_variable}
                          onChange={(event) =>
                            updateChoice(index, {
                              env_variable: event.target.value,
                            })
                          }
                          className="h-10 font-mono"
                          placeholder="8192"
                        />
                        {errors[`children.${index}.env_variable`] && (
                          <p className="text-xs text-destructive">
                            {errors[`children.${index}.env_variable`]}
                          </p>
                        )}
                      </div>
                    </div>
                    <PlanEditor
                      plans={choice.plans}
                      onChange={(plans) => updateChoice(index, { plans })}
                      options={options}
                      errors={scoped(errors, `children.${index}.`)}
                      disabled={!canSave}
                    />
                  </div>
                </div>
              )
            })}
            {(type !== 'checkbox' || choices.length === 0) && (
              <Button
                type="button"
                variant="outline"
                className="justify-self-start rounded-full"
                onClick={() =>
                  setChoices((current) => [
                    ...current,
                    {
                      key: nextKey(),
                      name: '',
                      env_variable: '',
                      services_count: 0,
                      plans: [defaultPlan()],
                    },
                  ])
                }
              >
                <Plus className="size-4" />
                {t('addChoice')}
              </Button>
            )}
          </section>
        )}

        <section className="grid gap-3 rounded-2xl border border-border/60 bg-card/60 p-5">
          <div>
            <h2 className="font-semibold">{t('products')}</h2>
            <p className="text-xs text-muted-foreground">
              {t('productsHint', { count: products.size })}
            </p>
          </div>
          <div className="overflow-hidden rounded-xl border border-border/60">
            <div className="relative border-b border-border/60">
              <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                type="search"
                value={filter}
                onChange={(event) => setFilter(event.target.value)}
                placeholder={t('filterProducts')}
                aria-label={t('filterProducts')}
                className="h-10 rounded-none border-0 pl-9 shadow-none focus-visible:ring-0"
              />
            </div>
            <div className="grid max-h-64 gap-0.5 overflow-y-auto p-2 sm:grid-cols-2">
              {visibleProducts.map((product) => (
                <label
                  key={product.id}
                  className="flex cursor-pointer items-center gap-3 rounded-lg px-2 py-1.5 text-sm hover:bg-muted/60"
                >
                  <Checkbox
                    checked={products.has(product.id)}
                    onCheckedChange={(checked) =>
                      setProducts((current) => {
                        const next = new Set(current)
                        if (checked) next.add(product.id)
                        else next.delete(product.id)
                        return next
                      })
                    }
                  />
                  <span className="min-w-0 flex-1 truncate">
                    {product.name}
                  </span>
                  {product.category && (
                    <span className="truncate text-xs text-muted-foreground">
                      {product.category}
                    </span>
                  )}
                </label>
              ))}
            </div>
          </div>
        </section>

        {canSave ? (
          (!option || dirty || saving) && (
            <div className="sticky bottom-4 z-10 flex justify-end rounded-2xl border border-border/60 bg-background/90 p-3 shadow-lg backdrop-blur">
              <Button
                type="submit"
                className="h-11 rounded-full px-8"
                disabled={saving}
              >
                {saving && <Spinner />}
                {option ? tCommon('save') : t('create')}
              </Button>
            </div>
          )
        ) : (
          <p className="text-sm text-muted-foreground">
            {tCommon('noPermission')}
          </p>
        )}
      </fieldset>
    </form>
  )
}
