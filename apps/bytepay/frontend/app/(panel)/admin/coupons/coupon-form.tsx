'use client'

import { useActionState, useMemo, useState } from 'react'

import { useFormDirty } from '@/packages/core/hooks/use-dirty'
import { initialFormState } from '@/packages/core/lib/form-state'
import type {
  AdminCouponDetail,
  AdminCouponOptions,
  CouponType,
} from '@/packages/core/types/admin'
import {
  FieldErrorText,
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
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
import {
  ToggleGroup,
  ToggleGroupItem,
} from '@/packages/ui/components/ui/toggle-group'
import { Dices, Search } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { saveCouponAction } from '../config-actions'

const randomCode = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(8)))
    .map((byte) => 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'[byte % 32])
    .join('')

export function CouponForm({
  coupon,
  options,
  canSave,
}: {
  coupon: AdminCouponDetail | null
  options: AdminCouponOptions
  canSave: boolean
}) {
  const t = useTranslations('admin.coupons')
  const tCommon = useTranslations('admin.common')
  const [state, action] = useActionState(
    saveCouponAction.bind(null, coupon?.id ?? null),
    initialFormState
  )
  const { dirty, formProps } = useFormDirty(state)

  const [type, setType] = useState<CouponType>(
    (state.values?.type as CouponType) ?? coupon?.type ?? 'percentage'
  )
  const [code, setCode] = useState(state.values?.code ?? coupon?.code ?? '')
  const [filter, setFilter] = useState('')
  const [selected, setSelected] = useState<Set<number>>(
    () => new Set(coupon?.product_ids ?? [])
  )

  const groups = useMemo(() => {
    const needle = filter.trim().toLowerCase()
    const map = new Map<string, AdminCouponOptions['products']>()
    for (const product of options.products) {
      if (
        needle &&
        !`${product.name} ${product.category ?? ''}`
          .toLowerCase()
          .includes(needle)
      )
        continue
      const key = product.category ?? t('uncategorised')
      map.set(key, [...(map.get(key) ?? []), product])
    }
    return [...map.entries()]
  }, [filter, options.products, t])

  const toggle = (id: number, on: boolean) =>
    setSelected((current) => {
      const next = new Set(current)
      if (on) next.add(id)
      else next.delete(id)
      return next
    })

  return (
    <form action={action} {...formProps} className="grid gap-8">
      <FormAlert state={state} />
      <fieldset disabled={!canSave} className="grid gap-8 disabled:opacity-70">
        <section className="grid gap-5">
          <h3 className="text-sm font-semibold">{t('discount')}</h3>
          <div className="grid gap-2">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor="code">{t('code')}</Label>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 rounded-full text-xs"
                onClick={() => setCode(randomCode())}
              >
                <Dices className="size-3.5" />
                {t('generate')}
              </Button>
            </div>
            <Input
              id="code"
              name="code"
              value={code}
              onChange={(event) => setCode(event.target.value.toUpperCase())}
              aria-invalid={state.fieldErrors?.code ? true : undefined}
              className="h-11 font-mono uppercase"
              autoComplete="off"
              required
            />
            <FieldErrorText state={state} name="code" />
          </div>

          <div className="grid gap-5 sm:grid-cols-2">
            <div className="grid gap-2">
              <Label>{t('type')}</Label>
              <input type="hidden" name="type" value={type} />
              <ToggleGroup
                type="single"
                variant="outline"
                value={type}
                onValueChange={(value) => value && setType(value as CouponType)}
                className="h-11 w-full"
              >
                <ToggleGroupItem value="percentage" className="h-11 flex-1">
                  {t('percentage')}
                </ToggleGroupItem>
                <ToggleGroupItem value="fixed" className="h-11 flex-1">
                  {t('fixed')}
                </ToggleGroupItem>
              </ToggleGroup>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="value">{t('value')}</Label>
              <div className="relative">
                <Input
                  id="value"
                  name="value"
                  type="number"
                  step="0.01"
                  min={0}
                  max={type === 'percentage' ? 100 : undefined}
                  defaultValue={state.values?.value ?? coupon?.value ?? ''}
                  className="h-11 pr-16"
                  required
                />
                <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-muted-foreground">
                  {type === 'percentage' ? '%' : options.default_currency}
                </span>
              </div>
              <FieldErrorText state={state} name="value" />
            </div>
          </div>

          <div className="grid gap-2">
            <Label htmlFor="applies_to">{t('appliesTo')}</Label>
            <Select
              name="applies_to"
              defaultValue={
                state.values?.applies_to ?? coupon?.applies_to ?? 'all'
              }
            >
              <SelectTrigger id="applies_to" className="h-11 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {(['all', 'price', 'setup_fee'] as const).map((value) => (
                  <SelectItem key={value} value={value}>
                    {t(`appliesToOptions.${value}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <FieldErrorText state={state} name="applies_to" />
          </div>
        </section>

        <section className="grid gap-5">
          <h3 className="text-sm font-semibold">{t('limits')}</h3>
          <div className="grid gap-5 sm:grid-cols-3">
            <TextField
              name="recurring"
              type="number"
              min={0}
              label={t('recurring')}
              hint={t('recurringHint')}
              state={state}
              defaultValue={coupon?.recurring ?? ''}
            />
            <TextField
              name="max_uses"
              type="number"
              min={0}
              label={t('maxUses')}
              hint={t('unlimitedHint')}
              state={state}
              defaultValue={coupon?.max_uses ?? ''}
            />
            <TextField
              name="max_uses_per_user"
              type="number"
              min={0}
              label={t('maxUsesPerUser')}
              hint={t('unlimitedHint')}
              state={state}
              defaultValue={coupon?.max_uses_per_user ?? ''}
            />
          </div>
          <div className="grid gap-5 sm:grid-cols-2">
            <TextField
              name="starts_at"
              type="date"
              label={t('startsAt')}
              hint={t('startsAtHint')}
              state={state}
              defaultValue={coupon?.starts_at ?? ''}
            />
            <TextField
              name="expires_at"
              type="date"
              label={t('expiresAt')}
              hint={t('expiresAtHint')}
              state={state}
              defaultValue={coupon?.expires_at ?? ''}
            />
          </div>
        </section>

        <section className="grid gap-3">
          <div className="flex flex-wrap items-end justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold">{t('products')}</h3>
              <p className="text-xs text-muted-foreground">
                {selected.size === 0
                  ? t('allProducts')
                  : t('selectedProducts', { count: selected.size })}
              </p>
            </div>
            {selected.size > 0 && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 rounded-full text-xs"
                onClick={() => setSelected(new Set())}
              >
                {t('clearProducts')}
              </Button>
            )}
          </div>
          {[...selected].map((id) => (
            <input key={id} type="hidden" name="product_ids" value={id} />
          ))}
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
            <div className="max-h-72 overflow-y-auto p-2">
              {groups.length === 0 ? (
                <p className="px-2 py-6 text-center text-sm text-muted-foreground">
                  {tCommon('noResults')}
                </p>
              ) : (
                groups.map(([category, products]) => (
                  <div key={category} className="py-1">
                    <p className="px-2 pb-1 pt-2 text-xs font-medium uppercase tracking-wide text-muted-foreground">
                      {category}
                    </p>
                    {products.map((product) => (
                      <label
                        key={product.id}
                        className="flex cursor-pointer items-center gap-3 rounded-lg px-2 py-1.5 text-sm hover:bg-muted/60"
                      >
                        <Checkbox
                          checked={selected.has(product.id)}
                          onCheckedChange={(checked) =>
                            toggle(product.id, checked === true)
                          }
                        />
                        <span className="min-w-0 flex-1 truncate">
                          {product.name}
                        </span>
                        <span className="text-xs text-muted-foreground">
                          #{product.id}
                        </span>
                      </label>
                    ))}
                  </div>
                ))
              )}
            </div>
          </div>
          <FieldErrorText state={state} name="product_ids" />
        </section>
      </fieldset>

      {canSave ? (
        <SubmitButton
          className="sm:w-auto sm:justify-self-end sm:px-8"
          disabled={!!coupon && !dirty}
        >
          {coupon ? tCommon('save') : t('create')}
        </SubmitButton>
      ) : (
        <p className="text-sm text-muted-foreground">
          {tCommon('noPermission')}
        </p>
      )}
    </form>
  )
}
