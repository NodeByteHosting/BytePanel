'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type { AdminUserDetail } from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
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

import { setCreditAction } from '../../manage-actions'

export function CreditsForm({ user }: { user: AdminUserDetail }) {
  const t = useTranslations('admin.manage')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const balance = (code: string) =>
    user.credit_balances.find((credit) => credit.currency_code === code)
      ?.amount ?? '0.00'
  const [currency, setCurrency] = useState(
    user.credit_balances[0]?.currency_code ?? user.currencies[0] ?? ''
  )
  const [amount, setAmount] = useState(() => balance(currency))
  const [error, setError] = useState<string | null>(null)
  const [pending, start] = useTransition()

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await setCreditAction(user.id, currency, amount)
      if (!result.ok) {
        setError(Object.values(result.fieldErrors)[0] ?? result.error)
        return
      }
      setError(null)
      toast.success(result.message)
      router.refresh()
    })
  }

  return (
    <form onSubmit={save} className="grid gap-3">
      <p className="text-sm text-muted-foreground">{t('creditsHint')}</p>
      <div className="flex gap-2">
        <Select
          value={currency}
          onValueChange={(value) => {
            setCurrency(value)
            setAmount(balance(value))
          }}
        >
          <SelectTrigger className="h-11 w-24 shrink-0" aria-label={t('currency')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {user.currencies.map((code) => (
              <SelectItem key={code} value={code}>
                {code}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Input
          type="number"
          step="0.01"
          min="0"
          value={amount}
          onChange={(event) => setAmount(event.target.value)}
          className="h-11 min-w-0"
          aria-label={t('creditBalance')}
          required
        />
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Button
        type="submit"
        className="h-10 rounded-full"
        disabled={pending || !currency || amount === balance(currency)}
      >
        {pending && <Spinner />}
        {tCommon('save')}
      </Button>
    </form>
  )
}
