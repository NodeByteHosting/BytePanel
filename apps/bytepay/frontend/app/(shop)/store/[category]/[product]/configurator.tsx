'use client'

import { useEffect, useRef, useState, useTransition } from 'react'

import type {
  CheckoutField,
  ConfigurePreview,
  StoreConfigOption,
  StorePrice,
  StoreProductDetail,
} from '@/packages/core/types/api'
import { StorePriceLabel } from '@/packages/ui/components/store/store-price'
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
import { Slider } from '@/packages/ui/components/ui/slider'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Check, ShoppingCart } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

import {
  type ProductSelection,
  addToCartAction,
  previewProductAction,
} from '../../actions'

interface ConfiguratorProps {
  category: string
  product: StoreProductDetail
  initial: ConfigurePreview
  itemId?: number
}

const PREVIEW_DEBOUNCE_MS = 250

function Choice({
  selected,
  onSelect,
  title,
  detail,
  disabled,
  hint,
}: {
  selected: boolean
  onSelect: () => void
  title: React.ReactNode
  detail?: React.ReactNode
  disabled?: boolean
  hint?: string | null
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      disabled={disabled}
      onClick={onSelect}
      className={cn(
        'flex w-full items-start gap-3 rounded-xl border p-4 text-left text-sm transition-all disabled:cursor-not-allowed disabled:opacity-50',
        selected
          ? 'border-primary bg-primary/10 shadow-sm shadow-primary/10'
          : 'border-border/60 bg-background/40 hover:border-primary/40 hover:bg-primary/5'
      )}
    >
      <span
        className={cn(
          'mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border-2 transition-colors',
          selected ? 'border-primary' : 'border-muted-foreground/40'
        )}
      >
        {selected && <span className="size-1.5 rounded-full bg-primary" />}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block font-semibold">{title}</span>
        {detail && (
          <span className="mt-0.5 block text-muted-foreground">{detail}</span>
        )}
        {hint && (
          <span className="mt-0.5 block text-xs text-muted-foreground">
            {hint}
          </span>
        )}
      </span>
    </button>
  )
}

function Section({
  title,
  description,
  children,
}: {
  title: React.ReactNode
  description?: string | null
  children: React.ReactNode
}) {
  return (
    <section className="space-y-4 rounded-2xl border border-border/60 bg-card/40 p-5 [counter-increment:step] sm:p-6">
      <div className="flex items-start gap-3">
        <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-primary/15 text-xs font-bold text-primary before:[content:counter(step)]" />
        <div className="min-w-0">
          <h2 className="font-semibold">{title}</h2>
          {description && (
            <p className="text-sm text-muted-foreground">{description}</p>
          )}
        </div>
      </div>
      {children}
    </section>
  )
}

export function Configurator({
  category,
  product,
  initial,
  itemId,
}: ConfiguratorProps) {
  const t = useTranslations('store')
  const tb = useTranslations('billing')
  const [selection, setSelection] = useState<ProductSelection>({
    planId: initial.plan_id,
    configOptions: initial.config_options,
    checkoutConfig: initial.checkout_config,
  })
  const [preview, setPreview] = useState(initial)
  const [previewing, startPreview] = useTransition()
  const [adding, startAdding] = useTransition()
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const latest = useRef(0)

  const plan =
    product.plans.find((p) => p.id === selection.planId) ?? product.plans[0]

  // Re-price (and refresh dependent checkout fields) whenever the selection changes
  const update = (next: ProductSelection) => {
    setSelection(next)
    if (timer.current) clearTimeout(timer.current)
    timer.current = setTimeout(() => {
      const request = ++latest.current
      startPreview(async () => {
        const result = await previewProductAction(category, product.slug, next)
        // Ignore responses that arrive after a newer request
        if (request !== latest.current || !result.ok) return
        setPreview(result.data)
        // Server may fill defaults for fields that just appeared (e.g. eggs after picking a nest)
        setSelection((current) => ({
          ...current,
          checkoutConfig: {
            ...result.data.checkout_config,
            ...pickDefined(current.checkoutConfig, result.data.checkout_fields),
          },
        }))
      })
    }, PREVIEW_DEBOUNCE_MS)
  }

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current)
    },
    []
  )

  const setOption = (id: number, value: string | number | boolean | null) =>
    update({
      ...selection,
      configOptions: { ...selection.configOptions, [id]: value },
    })
  const setCheckout = (name: string, value: string | null) =>
    update({
      ...selection,
      checkoutConfig: { ...selection.checkoutConfig, [name]: value },
    })

  const add = () => {
    setErrors({})
    setFormError(null)
    startAdding(async () => {
      const result = await addToCartAction(product.id, selection, itemId)
      // Only failures come back; success redirects to the cart
      if (result.fieldErrors) setErrors(result.fieldErrors)
      if (result.error) setFormError(result.error)
    })
  }

  const optionPrice = (
    option: StoreConfigOption,
    childId: number
  ): StorePrice | undefined =>
    option.children.find((c) => c.id === childId)?.prices[String(plan.id)]

  const priceTag = (price?: StorePrice) =>
    price && !price.free && price.price && Number(price.price.amount) > 0
      ? `+${price.price.formatted}`
      : null

  const selectedSummary = product.config_options
    .map((option) => {
      const value = selection.configOptions[option.id]
      if (option.type === 'checkbox')
        return value ? { name: option.name, value: t('yes') } : null
      if (option.type === 'text' || option.type === 'number')
        return value ? { name: option.name, value: String(value) } : null
      const child = option.children.find((c) => c.id === Number(value))
      return child ? { name: option.name, value: child.name } : null
    })
    .filter((entry): entry is { name: string; value: string } => entry !== null)

  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]">
      <div className="space-y-4 [counter-reset:step]">
        <h2 className="text-xl font-bold tracking-tight">
          {t('configureTitle')}
        </h2>
        {product.plans.length <= 1 &&
          product.config_options.length === 0 &&
          preview.checkout_fields.length === 0 && (
            <div className="flex flex-col items-center gap-3 rounded-2xl border border-dashed border-border/80 px-6 py-12 text-center">
              <span className="flex size-12 items-center justify-center rounded-xl bg-primary/10 text-primary">
                <Check className="size-6" />
              </span>
              <p className="font-medium">{t('nothingToConfigure')}</p>
              <p className="max-w-sm text-sm text-muted-foreground">
                {t('nothingToConfigureHint')}
              </p>
            </div>
          )}
        {product.plans.length > 1 && (
          <Section title={t('billingCycle')}>
            <div
              role="radiogroup"
              className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3"
            >
              {product.plans.map((p) => (
                <Choice
                  key={p.id}
                  selected={p.id === selection.planId}
                  onSelect={() => update({ ...selection, planId: p.id })}
                  disabled={!p.available}
                  title={
                    p.type === 'recurring' && p.billing_unit
                      ? tb(`cycle.${p.billing_unit}`, {
                          count: p.billing_period,
                        })
                      : p.name
                  }
                  detail={<StorePriceLabel price={p} plan={p} />}
                />
              ))}
            </div>
            {errors.plan_id && (
              <p className="text-sm text-destructive">{errors.plan_id}</p>
            )}
          </Section>
        )}

        {product.config_options.map((option) => {
          const value = selection.configOptions[option.id]
          const error = errors[`config_options.${option.id}`]

          return (
            <Section
              key={option.id}
              title={option.name}
              description={option.description}
            >
              {(option.type === 'select' || option.type === 'radio') &&
                (option.type === 'radio' || option.children.length <= 4 ? (
                  <div role="radiogroup" className="grid gap-2 sm:grid-cols-2">
                    {option.children.map((child) => (
                      <Choice
                        key={child.id}
                        selected={Number(value) === child.id}
                        onSelect={() => setOption(option.id, child.id)}
                        title={child.name}
                        detail={priceTag(optionPrice(option, child.id))}
                      />
                    ))}
                  </div>
                ) : (
                  <Select
                    value={value != null ? String(value) : undefined}
                    onValueChange={(v) => setOption(option.id, Number(v))}
                  >
                    <SelectTrigger className="h-11 w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {option.children.map((child) => (
                        <SelectItem key={child.id} value={String(child.id)}>
                          {child.name}
                          {priceTag(optionPrice(option, child.id)) && (
                            <span className="ml-2 text-muted-foreground">
                              {priceTag(optionPrice(option, child.id))}
                            </span>
                          )}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ))}

              {option.type === 'slider' && option.children.length > 0 && (
                <SliderOption
                  option={option}
                  value={Number(value)}
                  onChange={(id) => setOption(option.id, id)}
                  priceTag={(id) => priceTag(optionPrice(option, id))}
                />
              )}

              {option.type === 'checkbox' && (
                <label className="flex cursor-pointer items-center justify-between gap-4 rounded-xl border border-border/60 bg-background/40 p-4">
                  <span className="text-sm">
                    {option.children[0]?.name ?? option.name}
                    {priceTag(optionPrice(option, option.children[0]?.id)) && (
                      <span className="ml-2 text-muted-foreground">
                        {priceTag(optionPrice(option, option.children[0]?.id))}
                      </span>
                    )}
                  </span>
                  <Switch
                    checked={Boolean(value)}
                    onCheckedChange={(checked) => setOption(option.id, checked)}
                  />
                </label>
              )}

              {(option.type === 'text' || option.type === 'number') && (
                <Input
                  type={option.type}
                  className="h-11"
                  value={value != null ? String(value) : ''}
                  onChange={(event) => setOption(option.id, event.target.value)}
                  aria-invalid={error ? true : undefined}
                />
              )}

              {error && <p className="text-sm text-destructive">{error}</p>}
            </Section>
          )
        })}

        {preview.checkout_fields.map((field) => (
          <CheckoutFieldInput
            key={field.name}
            field={field}
            value={selection.checkoutConfig[field.name] ?? null}
            onChange={(v) => setCheckout(field.name, v)}
            error={errors[`checkout_config.${field.name}`]}
          />
        ))}
      </div>

      {/* Order summary */}
      <aside className="lg:sticky lg:top-20 lg:self-start">
        <div className="relative space-y-5 overflow-hidden rounded-2xl border border-border/60 bg-card/60 p-5 sm:p-6">
          <div
            aria-hidden
            className="absolute inset-x-0 top-0 h-1 bg-linear-to-r from-primary via-primary to-accent"
          />
          <div>
            <p className="text-sm text-muted-foreground">{t('summary')}</p>
            <p className="text-lg font-semibold">{product.name}</p>
            <p className="text-sm text-muted-foreground">
              {plan.type === 'recurring' && plan.billing_unit
                ? tb(`cycle.${plan.billing_unit}`, {
                    count: plan.billing_period,
                  })
                : plan.type === 'free'
                  ? tb('free')
                  : tb('oneTime')}
            </p>
          </div>

          {selectedSummary.length > 0 && (
            <dl className="space-y-1.5 border-t border-border/60 pt-4 text-sm">
              {selectedSummary.map((entry) => (
                <div key={entry.name} className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">{entry.name}</dt>
                  <dd className="text-right font-medium">{entry.value}</dd>
                </div>
              ))}
            </dl>
          )}

          <dl
            className={cn(
              'space-y-1.5 border-t border-border/60 pt-4 text-sm transition-opacity',
              previewing && 'opacity-60'
            )}
          >
            <div className="flex justify-between">
              <dt className="text-muted-foreground">
                {plan.type === 'recurring' ? t('recurring') : t('price')}
              </dt>
              <dd className="font-medium tabular-nums">
                {preview.quote.free
                  ? tb('free')
                  : (preview.quote.price?.formatted ?? '—')}
              </dd>
            </div>
            {preview.quote.setup_fee && (
              <div className="flex justify-between">
                <dt className="text-muted-foreground">{t('setupFee')}</dt>
                <dd className="font-medium tabular-nums">
                  {preview.quote.setup_fee.formatted}
                </dd>
              </div>
            )}
            {preview.quote.tax && (
              <div className="flex justify-between text-xs text-muted-foreground">
                <dt>{t('includesTax')}</dt>
                <dd className="tabular-nums">{preview.quote.tax.formatted}</dd>
              </div>
            )}
            <div className="flex items-baseline justify-between border-t border-border/60 pt-3">
              <dt className="font-semibold">{t('dueToday')}</dt>
              <dd className="flex items-center gap-2 text-xl font-bold tabular-nums">
                {previewing && (
                  <Spinner className="size-4 text-muted-foreground" />
                )}
                {preview.quote.free
                  ? tb('free')
                  : (preview.quote.total?.formatted ?? '—')}
              </dd>
            </div>
          </dl>

          {(formError || errors.product_id) && (
            <p className="text-sm text-destructive">
              {formError ?? errors.product_id}
            </p>
          )}

          <Button
            onClick={add}
            disabled={adding || !plan.available}
            className="h-12 w-full rounded-full text-base"
          >
            {adding ? <Spinner /> : <ShoppingCart />}
            {itemId ? t('updateCart') : t('addToCart')}
          </Button>

          <ul className="space-y-2 border-t border-border/60 pt-4 text-xs text-muted-foreground">
            {(['instant', 'secure', 'support'] as const).map((key) => (
              <li key={key} className="flex items-center gap-2">
                <Check className="size-3.5 shrink-0 text-primary" />
                {t(`trust.${key}`)}
              </li>
            ))}
          </ul>
        </div>
      </aside>
    </div>
  )
}

/** Keep the user's values for fields that still exist after a preview. */
function pickDefined(
  values: Record<string, string | null>,
  fields: CheckoutField[]
) {
  const names = new Set(fields.map((f) => f.name))
  return Object.fromEntries(
    Object.entries(values).filter(
      ([name, value]) => names.has(name) && value != null
    )
  )
}

function SliderOption({
  option,
  value,
  onChange,
  priceTag,
}: {
  option: StoreConfigOption
  value: number
  onChange: (id: number) => void
  priceTag: (id: number) => string | null
}) {
  const index = Math.max(
    0,
    option.children.findIndex((c) => c.id === value)
  )
  const current = option.children[index]

  return (
    <div className="space-y-3 rounded-xl border border-border/60 bg-background/40 p-4">
      <div className="flex items-baseline justify-between">
        <span className="text-lg font-semibold">{current?.name}</span>
        {current && priceTag(current.id) && (
          <span className="text-sm text-muted-foreground">
            {priceTag(current.id)}
          </span>
        )}
      </div>
      <Slider
        min={0}
        max={option.children.length - 1}
        step={1}
        value={[index]}
        onValueChange={([i]) => onChange(option.children[i].id)}
        aria-label={option.name}
      />
      <div className="flex justify-between text-xs text-muted-foreground">
        <span>{option.children[0]?.name}</span>
        <span>{option.children[option.children.length - 1]?.name}</span>
      </div>
    </div>
  )
}

function CheckoutFieldInput({
  field,
  value,
  onChange,
  error,
}: {
  field: CheckoutField
  value: string | null
  onChange: (value: string | null) => void
  error?: string
}) {
  const id = `checkout-${field.name}`

  return (
    <Section title={field.label} description={field.description}>
      {field.options && field.options.length > 0 ? (
        field.options.length <= 6 ? (
          <div role="radiogroup" className="grid gap-2 sm:grid-cols-2">
            {field.options.map((option) => (
              <Choice
                key={option.value}
                selected={value === option.value}
                onSelect={() => onChange(option.value)}
                disabled={option.disabled}
                title={option.label}
                hint={option.hint}
              />
            ))}
          </div>
        ) : (
          <Select value={value ?? undefined} onValueChange={onChange}>
            <SelectTrigger id={id} className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {field.options.map((option) => (
                <SelectItem
                  key={option.value}
                  value={option.value}
                  disabled={option.disabled}
                >
                  {option.label}
                  {option.hint && (
                    <span className="ml-2 text-xs text-muted-foreground">
                      {option.hint}
                    </span>
                  )}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )
      ) : field.type === 'checkbox' ? (
        <div className="flex items-center gap-3">
          <Switch
            id={id}
            checked={value === '1' || value === 'true'}
            onCheckedChange={(checked) => onChange(checked ? '1' : '0')}
          />
          <Label htmlFor={id} className="font-normal">
            {field.label}
          </Label>
        </div>
      ) : (
        <Input
          id={id}
          type={field.type === 'number' ? 'number' : 'text'}
          className="h-11"
          value={value ?? ''}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
      {error && <p className="text-sm text-destructive">{error}</p>}
    </Section>
  )
}
