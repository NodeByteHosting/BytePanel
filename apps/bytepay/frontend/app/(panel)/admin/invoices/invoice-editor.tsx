'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminInvoiceDetail,
  AdminInvoiceEditItem,
  AdminInvoiceOptions,
  AdminUserRef,
} from '@/packages/core/types/admin'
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
import { Switch } from '@/packages/ui/components/ui/switch'
import { Link2, Plus, Trash2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { Field, ToggleRow } from '../_components/form-field'
import { UserPicker } from '../_components/user-picker'
import {
  createInvoiceAction,
  invoiceOptionsAction,
  updateInvoiceAction,
} from '../manage-actions'

const NONE = 'none'

type Line = AdminInvoiceEditItem & { key: string; quantity: number }

let counter = 0
const nextKey = () => `line-${++counter}`

const blankLine = (): Line => ({
  key: nextKey(),
  id: null,
  description: '',
  price: '',
  quantity: 1,
  service_id: null,
  linked: false,
})

function inDays(days: number) {
  const date = new Date()
  date.setDate(date.getDate() + days)
  return date.toISOString().slice(0, 10)
}

export function InvoiceEditor({
  options: initialOptions,
  invoice,
  customer,
  locked = false,
}: {
  options: AdminInvoiceOptions
  invoice?: AdminInvoiceDetail
  customer?: AdminUserRef | null
  locked?: boolean
}) {
  const t = useTranslations('admin.manage')
  const tInvoices = useTranslations('admin.invoices')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [options, setOptions] = useState(initialOptions)
  const [user, setUser] = useState<AdminUserRef | null>(customer ?? null)
  const [values, setValues] = useState(() => ({
    currency_code:
      invoice?.edit.currency_code ??
      options.default_currency ??
      options.currencies[0] ??
      '',
    due_at: invoice?.edit.due_at ?? inDays(7),
    number: invoice?.edit.number ?? '',
    send_email: true,
  }))
  const [lines, setLines] = useState<Line[]>(() =>
    invoice
      ? invoice.edit.items.map((item) => ({ ...item, key: nextKey() }))
      : [blankLine()]
  )
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({
    values,
    lines: lines.map((line) => ({ ...line, key: undefined })),
  })
  const [pending, start] = useTransition()

  const updateLine = (key: string, changes: Partial<Line>) =>
    setLines((current) =>
      current.map((line) => (line.key === key ? { ...line, ...changes } : line))
    )

  const pickUser = async (next: AdminUserRef | null) => {
    setUser(next)
    setLines((current) =>
      current.map((line) => (line.linked ? line : { ...line, service_id: null }))
    )
    const fresh = await invoiceOptionsAction(next?.id ?? null)
    if (fresh) setOptions(fresh)
  }

  const linkService = (key: string, value: string) => {
    const service = options.services.find(
      (entry) => String(entry.id) === value
    )
    const line = lines.find((entry) => entry.key === key)
    updateLine(key, {
      service_id: service?.id ?? null,
      ...(service && line && !line.description
        ? { description: service.name ?? '' }
        : {}),
      ...(service && line && !line.price ? { price: service.price } : {}),
    })
  }

  const total = lines.reduce(
    (sum, line) => sum + (Number(line.price) || 0) * (line.quantity || 0),
    0
  )

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const items = lines.map((line) => ({
        id: line.id,
        description: line.description.trim(),
        price: line.price,
        quantity: Number(line.quantity),
        service_id: line.service_id,
      }))
      const base = {
        due_at: values.due_at,
        number: values.number.trim() || null,
      }

      if (invoice) {
        const result = await updateInvoiceAction(invoice.id, {
          ...base,
          ...(locked ? {} : { items }),
        })
        if (!result.ok) {
          setErrors(result.fieldErrors)
          if (result.error) toast.error(result.error)
          return
        }
        setErrors({})
        markSaved()
        toast.success(result.message)
        router.refresh()
        return
      }

      if (!user) {
        setErrors({ user_id: t('customerRequired') })
        return
      }
      const result = await createInvoiceAction({
        ...base,
        user_id: user.id,
        currency_code: values.currency_code,
        send_email: values.send_email,
        items,
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      markSaved()
      toast.success(t('invoiceCreated'))
      router.push(`/admin/invoices/${result.data.id}`)
    })
  }

  const lineError = (index: number) =>
    ['description', 'price', 'quantity', 'service_id']
      .map((field) => errors[`items.${index}.${field}`])
      .find(Boolean)

  return (
    <form onSubmit={save} className="grid gap-5">
      {!invoice && (
        <Field id="invoice-user" label={t('customer')} error={errors.user_id}>
          <UserPicker id="invoice-user" value={user} onChange={pickUser} />
        </Field>
      )}

      <div className="grid gap-4 sm:grid-cols-3">
        <Field
          id="invoice-currency"
          label={t('currency')}
          error={errors.currency_code}
        >
          <Select
            value={values.currency_code}
            onValueChange={(value) =>
              setValues((current) => ({ ...current, currency_code: value }))
            }
            disabled={!!invoice}
          >
            <SelectTrigger id="invoice-currency" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {options.currencies.map((code) => (
                <SelectItem key={code} value={code}>
                  {code}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field id="invoice-due" label={tInvoices('due')} error={errors.due_at}>
          <Input
            id="invoice-due"
            type="date"
            value={values.due_at}
            onChange={(event) =>
              setValues((current) => ({ ...current, due_at: event.target.value }))
            }
            className="h-11"
            required
          />
        </Field>
        <Field
          id="invoice-number"
          label={t('invoiceNumber')}
          hint={t('invoiceNumberHint')}
          error={errors.number}
        >
          <Input
            id="invoice-number"
            value={values.number}
            onChange={(event) =>
              setValues((current) => ({ ...current, number: event.target.value }))
            }
            className="h-11 font-mono"
          />
        </Field>
      </div>

      <div className="grid gap-3">
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm font-medium">{t('lineItems')}</p>
          {locked && (
            <p className="text-xs text-muted-foreground">{t('itemsLocked')}</p>
          )}
        </div>
        {errors.items && (
          <p className="text-sm text-destructive">{errors.items}</p>
        )}
        <ul className="grid gap-3">
          {lines.map((line, index) => (
            <li
              key={line.key}
              className="grid gap-3 rounded-xl border border-border/60 p-3"
            >
              <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_5rem_8rem_auto] sm:items-end">
                <Field
                  id={`${line.key}-description`}
                  label={t('description')}
                >
                  <Input
                    id={`${line.key}-description`}
                    value={line.description}
                    onChange={(event) =>
                      updateLine(line.key, { description: event.target.value })
                    }
                    className="h-11"
                    disabled={locked}
                    required
                  />
                </Field>
                <Field id={`${line.key}-quantity`} label={t('qty')}>
                  <Input
                    id={`${line.key}-quantity`}
                    type="number"
                    min="1"
                    value={line.quantity}
                    onChange={(event) =>
                      updateLine(line.key, {
                        quantity: Number(event.target.value),
                      })
                    }
                    className="h-11"
                    disabled={locked}
                    required
                  />
                </Field>
                <Field
                  id={`${line.key}-price`}
                  label={t('unitPrice')}
                >
                  <Input
                    id={`${line.key}-price`}
                    type="number"
                    step="0.01"
                    value={line.price}
                    onChange={(event) =>
                      updateLine(line.key, { price: event.target.value })
                    }
                    className="h-11"
                    disabled={locked}
                    required
                  />
                </Field>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-11 rounded-full text-muted-foreground hover:text-destructive"
                  aria-label={t('removeLine')}
                  disabled={locked || lines.length === 1}
                  onClick={() =>
                    setLines((current) =>
                      current.filter((entry) => entry.key !== line.key)
                    )
                  }
                >
                  <Trash2 className="size-4" />
                </Button>
              </div>
              {line.linked && !line.service_id ? (
                <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
                  <Link2 className="size-3.5" />
                  {t('linkedOther')}
                </p>
              ) : (
                (options.services.length > 0 || line.service_id) && (
                  <Select
                    value={line.service_id ? String(line.service_id) : NONE}
                    onValueChange={(value) => linkService(line.key, value)}
                    disabled={locked}
                  >
                    <SelectTrigger
                      className="h-9 w-full sm:w-auto"
                      aria-label={t('linkService')}
                    >
                      <Link2 className="size-3.5 opacity-60" />
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value={NONE}>{t('noLinkedService')}</SelectItem>
                      {line.service_id &&
                        !options.services.some(
                          (entry) => entry.id === line.service_id
                        ) && (
                          <SelectItem value={String(line.service_id)}>
                            #{line.service_id}
                          </SelectItem>
                        )}
                      {options.services.map((entry) => (
                        <SelectItem key={entry.id} value={String(entry.id)}>
                          #{entry.id} · {entry.name ?? tCommon('none')}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )
              )}
              {lineError(index) && (
                <p className="text-sm text-destructive">{lineError(index)}</p>
              )}
            </li>
          ))}
        </ul>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Button
            type="button"
            variant="outline"
            className="rounded-full"
            disabled={locked}
            onClick={() => setLines((current) => [...current, blankLine()])}
          >
            <Plus className="size-4" />
            {t('addLine')}
          </Button>
          <p className="text-sm">
            {tInvoices('total')}{' '}
            <span className="font-semibold tabular-nums">
              {total.toFixed(2)} {values.currency_code}
            </span>
          </p>
        </div>
      </div>

      {!invoice && (
        <ToggleRow label={t('emailInvoice')}>
          <Switch
            checked={values.send_email}
            onCheckedChange={(on) =>
              setValues((current) => ({ ...current, send_email: on }))
            }
          />
        </ToggleRow>
      )}

      <Button
        type="submit"
        className="h-11 rounded-full sm:w-auto sm:justify-self-end sm:px-8"
        disabled={pending || (!!invoice && !dirty)}
      >
        {pending && <Spinner />}
        {invoice ? tCommon('save') : t('createInvoice')}
      </Button>
    </form>
  )
}
