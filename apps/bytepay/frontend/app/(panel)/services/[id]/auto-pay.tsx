'use client'

import { useState, useTransition } from 'react'

import Link from 'next/link'

import type { SavedPaymentMethod } from '@/packages/core/types/api'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { setServicePaymentMethodAction } from '../actions'

// Radix Select can't use an empty string as a value
const NONE = 'none'

interface AutoPayProps {
  serviceId: number
  current: string | null
  methods: SavedPaymentMethod[]
}

/** Pick the saved payment method this service's renewals are charged to. */
export function AutoPay({ serviceId, current, methods }: AutoPayProps) {
  const t = useTranslations('services.detail')
  const [value, setValue] = useState(current ?? NONE)
  const [pending, startTransition] = useTransition()

  const change = (next: string) => {
    const previous = value
    setValue(next)
    startTransition(async () => {
      const result = await setServicePaymentMethodAction(
        serviceId,
        next === NONE ? null : next
      )
      if (!result.ok) {
        setValue(previous)
        toast.error(result.error)
        return
      }
      toast.success(t('autoPaySaved'))
    })
  }

  return (
    <div className="grid gap-3">
      <p className="text-sm text-muted-foreground">{t('autoPayDescription')}</p>
      <div className="flex items-center gap-2">
        <Select value={value} onValueChange={change} disabled={pending}>
          <SelectTrigger className="h-10 w-full" aria-label={t('autoPay')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={NONE}>{t('autoPayNone')}</SelectItem>
            {methods.map((method) => (
              <SelectItem key={method.id} value={method.id}>
                {method.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {pending && <Spinner />}
      </div>
      <Link
        href="/account/payment-methods"
        className="text-sm text-primary hover:underline"
      >
        {t('autoPayManage')}
      </Link>
    </div>
  )
}
