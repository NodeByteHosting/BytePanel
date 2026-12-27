'use client'

import { useActionState, useState } from 'react'

import { useFormDirty } from '@/packages/core/hooks/use-dirty'
import {
  type FormState,
  initialFormState,
} from '@/packages/core/lib/form-state'
import type { AdminCurrency } from '@/packages/core/types/admin'
import {
  FieldErrorText,
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Pencil, Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { saveCurrencyAction } from '../config-actions'

function preview(format: string, prefix: string, suffix: string) {
  const [thousands, decimals] = [format[1], format[format.length - 3]]
  const amount = `1${thousands}234${decimals}50`
  return `${prefix}${amount}${suffix}`
}

export function CurrencyDialog({
  currency,
  formats,
}: {
  currency: AdminCurrency | null
  formats: string[]
}) {
  const t = useTranslations('admin.currencies')
  const tCommon = useTranslations('admin.common')
  const [open, setOpen] = useState(false)
  const [prefix, setPrefix] = useState(currency?.prefix ?? '')
  const [suffix, setSuffix] = useState(currency?.suffix ?? '')
  const [format, setFormat] = useState(currency?.format ?? formats[1])

  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await saveCurrencyAction(
        currency?.code ?? null,
        previous,
        formData
      )
      if (result.success) {
        toast.success(result.success)
        setOpen(false)
        return initialFormState
      }
      return result
    },
    initialFormState
  )
  const { dirty, formProps } = useFormDirty(state)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {currency ? (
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
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            {currency ? t('editTitle', { code: currency.code }) : t('new')}
          </DialogTitle>
          <DialogDescription>{t('dialogHint')}</DialogDescription>
        </DialogHeader>
        <form action={action} {...formProps} className="grid gap-4">
          <FormAlert state={state} />
          <div className="grid gap-4 sm:grid-cols-[7rem_minmax(0,1fr)]">
            <TextField
              name="code"
              label={t('code')}
              state={state}
              defaultValue={currency?.code}
              disabled={!!currency}
              maxLength={3}
              placeholder="EUR"
              className="font-mono uppercase"
              required
            />
            <TextField
              name="name"
              label={t('name')}
              state={state}
              defaultValue={currency?.name}
              placeholder="Euro"
              required
            />
          </div>
          <div className="grid grid-cols-2 gap-4">
            <TextField
              name="prefix"
              label={t('prefix')}
              state={state}
              defaultValue={currency?.prefix ?? ''}
              onChange={(event) => setPrefix(event.target.value)}
              maxLength={10}
            />
            <TextField
              name="suffix"
              label={t('suffix')}
              state={state}
              defaultValue={currency?.suffix ?? ''}
              onChange={(event) => setSuffix(event.target.value)}
              maxLength={10}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="format">{t('format')}</Label>
            <Select name="format" value={format} onValueChange={setFormat}>
              <SelectTrigger id="format" className="h-11 w-full font-mono">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {formats.map((value) => (
                  <SelectItem key={value} value={value} className="font-mono">
                    {value}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <FieldErrorText state={state} name="format" />
          </div>
          <p className="rounded-lg bg-muted/60 px-3 py-2 text-sm">
            <span className="text-muted-foreground">{t('preview')}: </span>
            <span className="font-medium tabular-nums">
              {preview(format, prefix, suffix)}
            </span>
          </p>
          <SubmitButton disabled={!!currency && !dirty}>
            {currency ? tCommon('save') : t('new')}
          </SubmitButton>
        </form>
      </DialogContent>
    </Dialog>
  )
}
