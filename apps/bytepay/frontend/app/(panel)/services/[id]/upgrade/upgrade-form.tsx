'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type { UpgradeOptions } from '@/packages/core/types/api'
import { Button } from '@/packages/ui/components/ui/button'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Check } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { upgradePreviewAction, upgradeServiceAction } from '../../actions'

export function UpgradeForm({
  serviceId,
  initial,
}: {
  serviceId: number
  initial: UpgradeOptions
}) {
  const t = useTranslations('services.upgrade')
  const router = useRouter()
  const [options, setOptions] = useState(initial)
  const [productId, setProductId] = useState(initial.product_id)
  const [values, setValues] = useState<Record<string, number | null>>(
    initial.values
  )
  const [previewing, startPreview] = useTransition()
  const [submitting, startSubmit] = useTransition()

  const refresh = (
    nextProduct: number,
    nextValues: Record<string, number | null>
  ) => {
    setProductId(nextProduct)
    setValues(nextValues)
    startPreview(async () => {
      const result = await upgradePreviewAction(
        serviceId,
        nextProduct,
        nextValues
      )
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setOptions(result.data)
      setValues(result.data.values)
    })
  }

  const submit = () =>
    startSubmit(async () => {
      const result = await upgradeServiceAction(serviceId, productId, values)
      // Paid upgrades redirect to the invoice; anything that returns here is an error or a completed upgrade
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(
        result.data.credited
          ? t('completedCredited', { amount: result.data.credited.formatted })
          : t('completed')
      )
      router.push(`/services/${serviceId}`)
    })

  const amount = Number(options.quote.amount.amount)

  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_20rem]">
      <div className="space-y-8">
        {options.targets.length > 1 && (
          <section className="space-y-3">
            <h2 className="font-semibold">{t('plan')}</h2>
            <div role="radiogroup" className="grid gap-2 sm:grid-cols-2">
              {options.targets.map((target) => (
                <button
                  key={target.id}
                  type="button"
                  role="radio"
                  aria-checked={productId === target.id}
                  onClick={() => refresh(target.id, {})}
                  className={cn(
                    'flex flex-col items-start gap-1 rounded-xl border p-4 text-left transition-colors',
                    productId === target.id
                      ? 'border-primary bg-primary/5 ring-1 ring-primary'
                      : 'border-border/70 hover:bg-muted/40'
                  )}
                >
                  <span className="flex w-full items-center justify-between font-medium">
                    {target.name}
                    {productId === target.id && (
                      <Check className="size-4 text-primary" />
                    )}
                  </span>
                  <span className="text-sm text-muted-foreground">
                    {target.price?.formatted}
                    {target.current && ` · ${t('current')}`}
                  </span>
                </button>
              ))}
            </div>
          </section>
        )}

        {options.config_options.length > 0 && (
          <section className="space-y-4">
            <h2 className="font-semibold">{t('options')}</h2>
            {options.config_options.map((option) => (
              <div key={option.id} className="grid gap-2">
                <Label htmlFor={`upgrade-option-${option.id}`}>
                  {option.name}
                </Label>
                <Select
                  value={
                    values[option.id] != null
                      ? String(values[option.id])
                      : undefined
                  }
                  onValueChange={(value) =>
                    refresh(productId, {
                      ...values,
                      [option.id]: Number(value),
                    })
                  }
                >
                  <SelectTrigger
                    id={`upgrade-option-${option.id}`}
                    className="h-11 w-full"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {option.children.map((child) => (
                      <SelectItem key={child.id} value={String(child.id)}>
                        {child.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            ))}
          </section>
        )}
      </div>

      <aside className="lg:sticky lg:top-20 lg:self-start">
        <div className="space-y-4 rounded-xl border border-border/60 bg-card/60 p-5">
          <div className={cn('transition-opacity', previewing && 'opacity-60')}>
            <p className="text-sm text-muted-foreground">
              {amount < 0 ? t('refund') : t('dueToday')}
            </p>
            <p className="flex items-center gap-2 text-2xl font-bold tabular-nums">
              {previewing && (
                <Spinner className="size-4 text-muted-foreground" />
              )}
              {amount < 0
                ? options.quote.amount.formatted.replace('-', '')
                : options.quote.amount.formatted}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {amount < 0
                ? options.quote.credit_on_downgrade
                  ? t('refundHint')
                  : t('noRefundHint')
                : t('prorationHint')}
            </p>
          </div>
          <Button
            onClick={submit}
            disabled={submitting || previewing}
            className="h-11 w-full rounded-full"
          >
            {submitting && <Spinner />}
            {amount > 0 ? t('continueToPayment') : t('confirm')}
          </Button>
        </div>
      </aside>
    </div>
  )
}
