'use client'

import { useActionState, useState } from 'react'

import { initialFormState } from '@/packages/core/lib/form-state'
import type { CreditOverview } from '@/packages/core/types/api'
import {
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { useTranslations } from 'next-intl'

import { depositCreditAction } from '../billing-actions'

function format(
  amount: number,
  currency: CreditOverview['currencies'][number] | undefined
) {
  const value = amount.toFixed(2)
  return currency
    ? `${currency.prefix ?? ''}${value}${currency.suffix ? ` ${currency.suffix}` : ''}`
    : value
}

export function TopUpForm({ overview }: { overview: CreditOverview }) {
  const t = useTranslations('account.credits')
  const [state, action] = useActionState(depositCreditAction, initialFormState)
  const initialCurrency = overview.currencies.some(
    (c) => c.code === overview.default_currency
  )
    ? overview.default_currency
    : (overview.currencies[0]?.code ?? '')
  const [currencyCode, setCurrencyCode] = useState(
    state.values?.currency || initialCurrency
  )
  const currency = overview.currencies.find((c) => c.code === currencyCode)

  return (
    <form action={action} className="grid gap-5">
      <FormAlert state={state} />
      <div className="grid gap-5 sm:grid-cols-[10rem_1fr]">
        <div className="grid gap-2">
          <Label htmlFor="field-currency">{t('currency')}</Label>
          <input type="hidden" name="currency" value={currencyCode} />
          <Select
            value={currencyCode}
            onValueChange={setCurrencyCode}
            disabled={overview.currencies.length < 2}
          >
            <SelectTrigger id="field-currency" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {overview.currencies.map((option) => (
                <SelectItem key={option.code} value={option.code}>
                  {option.code}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {state.fieldErrors?.currency && (
            <p className="text-sm text-destructive">
              {state.fieldErrors.currency}
            </p>
          )}
        </div>
        <TextField
          name="amount"
          type="number"
          inputMode="decimal"
          label={t('amount')}
          state={state}
          min={overview.minimum}
          max={overview.maximum}
          step="0.01"
          defaultValue={String(overview.minimum)}
          required
          hint={t('limits', {
            min: format(overview.minimum, currency),
            max: format(overview.maximum, currency),
            balance: format(overview.maximum_balance, currency),
          })}
        />
      </div>
      <SubmitButton className="sm:w-auto sm:justify-self-end sm:px-8">
        {t('submit')}
      </SubmitButton>
    </form>
  )
}
