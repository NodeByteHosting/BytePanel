'use client'

import { useActionState } from 'react'

import {
  type FormState,
  initialFormState,
} from '@/packages/core/lib/form-state'
import type { AdminInvoiceDetail } from '@/packages/core/types/admin'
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
import { toast } from 'sonner'

import { addPaymentAction } from '../../actions'

export function PaymentForm({ invoice }: { invoice: AdminInvoiceDetail }) {
  const t = useTranslations('admin.invoices')
  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await addPaymentAction(invoice.id, previous, formData)
      if (result.success) toast.success(result.success)
      return { ...result, success: undefined }
    },
    initialFormState
  )

  return (
    <form action={action} className="grid gap-4">
      <p className="text-sm text-muted-foreground">
        {t('addPaymentDescription')}
      </p>
      <FormAlert state={state} />
      <TextField
        name="amount"
        type="number"
        step="0.01"
        min="0.01"
        label={t('amount')}
        state={state}
        defaultValue={invoice.remaining.amount}
        hint={t('payRemaining', { amount: invoice.remaining.formatted })}
        required
      />
      <div className="grid gap-2">
        <Label htmlFor="gateway_id">{t('gateway')}</Label>
        <Select name="gateway_id" defaultValue="manual">
          <SelectTrigger id="gateway_id" className="h-11 w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="manual">{t('manual')}</SelectItem>
            {invoice.gateways.map((gateway) => (
              <SelectItem key={gateway.id} value={String(gateway.id)}>
                {gateway.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <TextField
        name="reference"
        label={t('reference')}
        placeholder={t('referencePlaceholder')}
        state={state}
      />
      <SubmitButton>{t('addPayment')}</SubmitButton>
    </form>
  )
}
