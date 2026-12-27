'use client'

import { useRef } from 'react'

import type {
  AdminPlanInput,
  AdminProductOptions,
  BillingUnit,
  PlanType,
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
import {
  ToggleGroup,
  ToggleGroupItem,
} from '@/packages/ui/components/ui/toggle-group'
import { ArrowDown, ArrowUp, Copy, Lock, Plus, Trash2, X } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

export type EditablePlan = AdminPlanInput & { key: string }

const UNITS: BillingUnit[] = ['day', 'week', 'month', 'year']

function ErrorText({ message }: { message?: string }) {
  return message ? <p className="text-xs text-destructive">{message}</p> : null
}

export function PlanEditor({
  plans,
  onChange,
  options,
  errors,
  disabled,
}: {
  plans: EditablePlan[]
  onChange: (plans: EditablePlan[]) => void
  options: Pick<AdminProductOptions, 'currencies' | 'default_currency'>
  errors: Record<string, string>
  disabled: boolean
}) {
  const t = useTranslations('admin.productEditor')

  const update = (index: number, patch: Partial<EditablePlan>) =>
    onChange(
      plans.map((plan, i) => (i === index ? { ...plan, ...patch } : plan))
    )

  const move = (index: number, by: number) => {
    const next = [...plans]
    const [item] = next.splice(index, 1)
    next.splice(index + by, 0, item)
    onChange(next)
  }

  const counter = useRef(0)
  const newKey = () => `new-${++counter.current}`

  const add = () =>
    onChange([
      ...plans,
      {
        key: newKey(),
        name: t('newPlanName'),
        type: 'recurring',
        billing_period: 1,
        billing_unit: 'month',
        prices: [
          {
            currency_code: options.default_currency,
            price: '',
            setup_fee: null,
          },
        ],
      },
    ])

  const currency = (code: string) =>
    options.currencies.find((entry) => entry.code === code)

  return (
    <div className="grid gap-4">
      {errors.plans && (
        <p className="rounded-lg bg-destructive/5 px-3 py-2 text-sm text-destructive">
          {errors.plans}
        </p>
      )}
      {plans.map((plan, index) => {
        const err = (field: string) => errors[`plans.${index}.${field}`]
        const used = plan.prices.map((price) => price.currency_code)
        const locked = (plan.services_count ?? 0) > 0
        return (
          <div
            key={plan.key}
            className="rounded-xl border border-border/60 bg-card/40"
          >
            <div className="flex flex-wrap items-center gap-2 border-b border-border/60 px-4 py-2.5">
              <span className="text-xs font-medium tabular-nums text-muted-foreground">
                #{index + 1}
              </span>
              <span className="min-w-0 flex-1 truncate text-sm font-medium">
                {plan.name || t('untitledPlan')}
              </span>
              {locked && (
                <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                  <Lock className="size-3" />
                  {t('inUse', { count: plan.services_count ?? 0 })}
                </span>
              )}
              <div className="flex items-center">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-8"
                  disabled={disabled || index === 0}
                  onClick={() => move(index, -1)}
                  aria-label={t('moveUp')}
                >
                  <ArrowUp className="size-4" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-8"
                  disabled={disabled || index === plans.length - 1}
                  onClick={() => move(index, 1)}
                  aria-label={t('moveDown')}
                >
                  <ArrowDown className="size-4" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-8"
                  disabled={disabled}
                  onClick={() =>
                    onChange([
                      ...plans.slice(0, index + 1),
                      {
                        ...plan,
                        id: null,
                        services_count: 0,
                        key: newKey(),
                        name: t('copyOf', { name: plan.name }),
                        prices: plan.prices.map((price) => ({ ...price })),
                      },
                      ...plans.slice(index + 1),
                    ])
                  }
                  aria-label={t('duplicatePlan')}
                >
                  <Copy className="size-4" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-8 text-muted-foreground hover:text-destructive"
                  disabled={disabled || locked || plans.length === 1}
                  title={locked ? t('cannotRemove') : undefined}
                  onClick={() => onChange(plans.filter((_, i) => i !== index))}
                  aria-label={t('removePlan')}
                >
                  <Trash2 className="size-4" />
                </Button>
              </div>
            </div>

            <div className="grid gap-4 p-4">
              <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_auto]">
                <div className="grid gap-1.5">
                  <Label htmlFor={`plan-${plan.key}-name`}>
                    {t('planName')}
                  </Label>
                  <Input
                    id={`plan-${plan.key}-name`}
                    value={plan.name}
                    onChange={(event) =>
                      update(index, { name: event.target.value })
                    }
                    className="h-10"
                    disabled={disabled}
                    aria-invalid={err('name') ? true : undefined}
                  />
                  <ErrorText message={err('name')} />
                </div>
                <div className="grid gap-1.5">
                  <Label>{t('planType')}</Label>
                  <ToggleGroup
                    type="single"
                    variant="outline"
                    value={plan.type}
                    disabled={disabled}
                    onValueChange={(value) =>
                      value &&
                      update(index, {
                        type: value as PlanType,
                        billing_period:
                          value === 'recurring'
                            ? (plan.billing_period ?? 1)
                            : null,
                        billing_unit:
                          value === 'recurring'
                            ? (plan.billing_unit ?? 'month')
                            : null,
                      })
                    }
                    className="h-10"
                  >
                    {(['recurring', 'one-time', 'free'] as const).map(
                      (type) => (
                        <ToggleGroupItem
                          key={type}
                          value={type}
                          className="h-10 px-3 text-xs"
                        >
                          {t(`types.${type}`)}
                        </ToggleGroupItem>
                      )
                    )}
                  </ToggleGroup>
                </div>
              </div>

              {plan.type === 'recurring' && (
                <div className="grid gap-1.5">
                  <Label htmlFor={`plan-${plan.key}-period`}>
                    {t('billedEvery')}
                  </Label>
                  <div className="flex gap-2">
                    <Input
                      id={`plan-${plan.key}-period`}
                      type="number"
                      min={1}
                      value={plan.billing_period ?? ''}
                      onChange={(event) =>
                        update(index, {
                          billing_period:
                            event.target.value === ''
                              ? null
                              : Number(event.target.value),
                        })
                      }
                      className="h-10 w-24"
                      disabled={disabled}
                      aria-invalid={err('billing_period') ? true : undefined}
                    />
                    <Select
                      value={plan.billing_unit ?? undefined}
                      onValueChange={(value) =>
                        update(index, { billing_unit: value as BillingUnit })
                      }
                      disabled={disabled}
                    >
                      <SelectTrigger className="h-10 w-36">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {UNITS.map((unit) => (
                          <SelectItem key={unit} value={unit}>
                            {t(`units.${unit}`, {
                              count: plan.billing_period ?? 1,
                            })}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <ErrorText
                    message={err('billing_period') ?? err('billing_unit')}
                  />
                </div>
              )}

              {plan.type !== 'free' && (
                <div className="grid gap-2">
                  <div className="hidden grid-cols-[7rem_minmax(0,1fr)_minmax(0,1fr)_2rem] gap-2 text-xs font-medium text-muted-foreground sm:grid">
                    <span>{t('currency')}</span>
                    <span>{t('price')}</span>
                    <span>{t('setupFee')}</span>
                  </div>
                  {plan.prices.map((price, priceIndex) => {
                    const info = currency(price.currency_code)
                    const setPrice = (patch: Partial<typeof price>) =>
                      update(index, {
                        prices: plan.prices.map((entry, i) =>
                          i === priceIndex ? { ...entry, ...patch } : entry
                        ),
                      })
                    const perr = (field: string) =>
                      err(`prices.${priceIndex}.${field}`)
                    return (
                      <div key={priceIndex} className="grid gap-1">
                        <div className="grid grid-cols-[6.5rem_minmax(0,1fr)_2rem] gap-2 sm:grid-cols-[7rem_minmax(0,1fr)_minmax(0,1fr)_2rem]">
                          <Select
                            value={price.currency_code}
                            onValueChange={(value) =>
                              setPrice({ currency_code: value })
                            }
                            disabled={disabled}
                          >
                            <SelectTrigger
                              className="order-1 h-10 font-mono"
                              aria-label={t('currency')}
                            >
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {options.currencies
                                .filter(
                                  (entry) =>
                                    entry.code === price.currency_code ||
                                    !used.includes(entry.code)
                                )
                                .map((entry) => (
                                  <SelectItem
                                    key={entry.code}
                                    value={entry.code}
                                    className="font-mono"
                                  >
                                    {entry.code}
                                  </SelectItem>
                                ))}
                            </SelectContent>
                          </Select>
                          <div className="relative order-2 flex items-center">
                            {info?.prefix && (
                              <span className="pointer-events-none absolute left-3 text-sm text-muted-foreground">
                                {info.prefix}
                              </span>
                            )}
                            <Input
                              type="number"
                              step="0.01"
                              min={0}
                              inputMode="decimal"
                              value={price.price}
                              onChange={(event) =>
                                setPrice({ price: event.target.value })
                              }
                              placeholder="0.00"
                              aria-label={t('price')}
                              aria-invalid={perr('price') ? true : undefined}
                              className={cn(
                                'h-10 tabular-nums',
                                info?.prefix && 'pl-8'
                              )}
                              disabled={disabled}
                            />
                          </div>
                          <Input
                            type="number"
                            step="0.01"
                            min={0}
                            inputMode="decimal"
                            value={price.setup_fee ?? ''}
                            onChange={(event) =>
                              setPrice({
                                setup_fee:
                                  event.target.value === ''
                                    ? null
                                    : event.target.value,
                              })
                            }
                            placeholder={t('noSetupFee')}
                            aria-label={t('setupFee')}
                            className="order-4 col-span-2 h-10 tabular-nums sm:order-3 sm:col-span-1"
                            disabled={disabled}
                          />
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="order-3 size-10 text-muted-foreground hover:text-destructive sm:order-4"
                            disabled={disabled || plan.prices.length === 1}
                            onClick={() =>
                              update(index, {
                                prices: plan.prices.filter(
                                  (_, i) => i !== priceIndex
                                ),
                              })
                            }
                            aria-label={t('removePrice')}
                          >
                            <X className="size-4" />
                          </Button>
                        </div>
                        <ErrorText
                          message={
                            perr('currency_code') ??
                            perr('price') ??
                            perr('setup_fee')
                          }
                        />
                      </div>
                    )
                  })}
                  <ErrorText message={err('prices')} />
                  {used.length < options.currencies.length && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="justify-self-start rounded-full"
                      disabled={disabled}
                      onClick={() =>
                        update(index, {
                          prices: [
                            ...plan.prices,
                            {
                              currency_code:
                                options.currencies.find(
                                  (entry) => !used.includes(entry.code)
                                )?.code ?? '',
                              price: '',
                              setup_fee: null,
                            },
                          ],
                        })
                      }
                    >
                      <Plus className="size-3.5" />
                      {t('addCurrency')}
                    </Button>
                  )}
                </div>
              )}
            </div>
          </div>
        )
      })}
      <Button
        type="button"
        variant="outline"
        className="justify-self-start rounded-full"
        onClick={add}
        disabled={disabled}
      >
        <Plus className="size-4" />
        {t('addPlan')}
      </Button>
    </div>
  )
}
