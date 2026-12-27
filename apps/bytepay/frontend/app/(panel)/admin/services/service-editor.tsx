'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminServiceDetail,
  AdminServiceOptions,
  AdminUserRef,
} from '@/packages/core/types/admin'
import type { ServiceStatus } from '@/packages/core/types/api'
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
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { Field, ToggleRow } from '../_components/form-field'
import { UserPicker } from '../_components/user-picker'
import {
  createServiceAction,
  serviceOptionsAction,
  updateServiceDetailsAction,
} from '../manage-actions'

const NONE = 'none'

function initial(
  service: AdminServiceDetail | undefined,
  options: AdminServiceOptions
) {
  return {
    product_id: service ? String(service.edit.product_id) : '',
    plan_id: service ? String(service.edit.plan_id) : '',
    currency_code:
      service?.currency_code ??
      options.default_currency ??
      options.currencies[0] ??
      '',
    quantity: String(service?.edit.quantity ?? 1),
    price: service?.unit_price ?? '',
    status: service?.status ?? 'active',
    expires_at: service?.edit.expires_at?.slice(0, 10) ?? '',
    coupon_id: service?.edit.coupon_id ? String(service.edit.coupon_id) : NONE,
    billing_agreement_id: service?.edit.billing_agreement_id
      ? String(service.edit.billing_agreement_id)
      : NONE,
    subscription_id: service?.edit.subscription_id ?? '',
    configs: Object.fromEntries(
      (service?.edit.configs ?? []).map((config) => [
        String(config.option_id),
        String(config.value_id),
      ])
    ) as Record<string, string>,
  }
}

export function ServiceEditor({
  options: initialOptions,
  service,
  customer,
}: {
  options: AdminServiceOptions
  service?: AdminServiceDetail
  customer?: AdminUserRef | null
}) {
  const t = useTranslations('admin.manage')
  const tServices = useTranslations('admin.services')
  const tCommon = useTranslations('admin.common')
  const tStatus = useTranslations('status.service')
  const router = useRouter()
  const editing = !!service
  const [options, setOptions] = useState(initialOptions)
  const [user, setUser] = useState<AdminUserRef | null>(customer ?? null)
  const [values, setValues] = useState(() => initial(service, initialOptions))
  const [flags, setFlags] = useState({
    create_invoice: true,
    send_email: true,
    provision: true,
    notify: true,
    recalculate_price: false,
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({ values, flags })
  const [pending, start] = useTransition()

  const set = <K extends keyof typeof values>(
    key: K,
    value: (typeof values)[K]
  ) => setValues((current) => ({ ...current, [key]: value }))

  const product = options.products.find(
    (entry) => String(entry.id) === values.product_id
  )
  const plan = product?.plans.find(
    (entry) => String(entry.id) === values.plan_id
  )
  const planPrice = plan?.prices.find(
    (price) => price.currency_code === values.currency_code
  )

  const pickUser = async (next: AdminUserRef | null) => {
    setUser(next)
    const fresh = await serviceOptionsAction(next?.id ?? null)
    if (fresh) setOptions(fresh)
  }

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const payload = {
        product_id: Number(values.product_id),
        plan_id: Number(values.plan_id),
        currency_code: values.currency_code,
        quantity: Number(values.quantity),
        price: values.price === '' ? null : values.price,
        status: values.status,
        expires_at: values.expires_at || null,
        coupon_id: values.coupon_id === NONE ? null : Number(values.coupon_id),
        configs: Object.entries(values.configs)
          .filter(([, value]) => value && value !== NONE)
          .map(([option, value]) => ({
            option_id: Number(option),
            value_id: Number(value),
          })),
      }

      if (service) {
        const result = await updateServiceDetailsAction(service.id, {
          ...payload,
          price: payload.price ?? service.unit_price,
          billing_agreement_id:
            values.billing_agreement_id === NONE
              ? null
              : Number(values.billing_agreement_id),
          subscription_id: values.subscription_id.trim() || null,
          recalculate_price: flags.recalculate_price,
        })
        if (!result.ok) {
          setErrors(result.fieldErrors)
          if (result.error) toast.error(result.error)
          return
        }
        setErrors({})
        setFlags((current) => ({ ...current, recalculate_price: false }))
        markSaved()
        toast.success(result.message)
        router.refresh()
        return
      }

      if (!user) {
        setErrors({ user_id: t('customerRequired') })
        return
      }
      const result = await createServiceAction({
        ...payload,
        user_id: user.id,
        create_invoice: flags.create_invoice,
        send_email: flags.create_invoice && flags.send_email,
        provision: flags.provision && !!product?.has_server,
        notify: flags.notify,
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      markSaved()
      if (result.data.note) toast.warning(result.data.note)
      else toast.success(t('serviceCreated'))
      router.push(`/admin/services/${result.data.id}`)
    })
  }

  return (
    <form onSubmit={save} className="grid gap-5">
      {!editing && (
        <Field id="service-user" label={t('customer')} error={errors.user_id}>
          <UserPicker id="service-user" value={user} onChange={pickUser} />
        </Field>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          id="service-product"
          label={tServices('product')}
          error={errors.product_id}
        >
          <Select
            value={values.product_id}
            onValueChange={(value) =>
              setValues((current) => ({
                ...current,
                product_id: value,
                plan_id: '',
                configs: {},
              }))
            }
          >
            <SelectTrigger id="service-product" className="h-11 w-full">
              <SelectValue placeholder={t('pickProduct')} />
            </SelectTrigger>
            <SelectContent>
              {options.products.map((entry) => (
                <SelectItem key={entry.id} value={String(entry.id)}>
                  {entry.category
                    ? `${entry.category} › ${entry.name}`
                    : entry.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field id="service-plan" label={t('plan')} error={errors.plan_id}>
          <Select
            value={values.plan_id}
            onValueChange={(value) => set('plan_id', value)}
            disabled={!product}
          >
            <SelectTrigger id="service-plan" className="h-11 w-full">
              <SelectValue placeholder={t('pickPlan')} />
            </SelectTrigger>
            <SelectContent>
              {product?.plans.map((entry) => (
                <SelectItem key={entry.id} value={String(entry.id)}>
                  {entry.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      </div>

      {product && product.config_options.length > 0 && (
        <div className="grid gap-4 sm:grid-cols-2">
          {product.config_options.map((option) => (
            <Field
              key={option.id}
              id={`service-config-${option.id}`}
              label={option.name}
            >
              <Select
                value={values.configs[String(option.id)] ?? NONE}
                onValueChange={(value) =>
                  set('configs', {
                    ...values.configs,
                    [String(option.id)]: value,
                  })
                }
              >
                <SelectTrigger
                  id={`service-config-${option.id}`}
                  className="h-11 w-full"
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={NONE}>{tCommon('none')}</SelectItem>
                  {option.values.map((choice) => (
                    <SelectItem key={choice.id} value={String(choice.id)}>
                      {choice.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          ))}
          {Object.keys(errors)
            .filter((key) => key.startsWith('configs.'))
            .map((key) => (
              <p key={key} className="text-sm text-destructive sm:col-span-2">
                {errors[key]}
              </p>
            ))}
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-3">
        <Field
          id="service-currency"
          label={t('currency')}
          error={errors.currency_code}
        >
          <Select
            value={values.currency_code}
            onValueChange={(value) => set('currency_code', value)}
          >
            <SelectTrigger id="service-currency" className="h-11 w-full">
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
        <Field
          id="service-price"
          label={tServices('unitPrice', { currency: values.currency_code })}
          error={errors.price}
          hint={
            editing
              ? undefined
              : planPrice
                ? t('priceFromPlan', { price: planPrice.price })
                : t('priceAuto')
          }
        >
          <Input
            id="service-price"
            type="number"
            step="0.01"
            min="0"
            value={values.price}
            placeholder={planPrice?.price ?? ''}
            onChange={(event) => set('price', event.target.value)}
            className="h-11"
            required={editing}
            disabled={editing && flags.recalculate_price}
          />
        </Field>
        <Field
          id="service-quantity"
          label={t('quantity')}
          error={errors.quantity}
        >
          <Input
            id="service-quantity"
            type="number"
            min="1"
            value={values.quantity}
            onChange={(event) => set('quantity', event.target.value)}
            className="h-11"
            required
          />
        </Field>
      </div>

      <div className="grid gap-4 sm:grid-cols-3">
        <Field
          id="service-status"
          label={tServices('statusOverride')}
          error={errors.status}
        >
          <Select
            value={values.status}
            onValueChange={(value) => set('status', value as ServiceStatus)}
          >
            <SelectTrigger id="service-status" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {options.statuses
                .filter((status) => editing || status !== 'cancelled')
                .map((status) => (
                  <SelectItem key={status} value={status}>
                    {tStatus(status)}
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
        </Field>
        <Field
          id="service-expires"
          label={tServices('expiresAt')}
          error={errors.expires_at}
          hint={editing ? undefined : t('expiresAuto')}
        >
          <Input
            id="service-expires"
            type="date"
            value={values.expires_at}
            onChange={(event) => set('expires_at', event.target.value)}
            className="h-11"
          />
        </Field>
        <Field id="service-coupon" label={t('coupon')} error={errors.coupon_id}>
          <Select
            value={values.coupon_id}
            onValueChange={(value) => set('coupon_id', value)}
          >
            <SelectTrigger id="service-coupon" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={NONE}>{tCommon('none')}</SelectItem>
              {options.coupons.map((coupon) => (
                <SelectItem key={coupon.id} value={String(coupon.id)}>
                  {coupon.code}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      </div>

      {editing && (
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            id="service-agreement"
            label={t('billingAgreement')}
            error={errors.billing_agreement_id}
          >
            <Select
              value={values.billing_agreement_id}
              onValueChange={(value) => set('billing_agreement_id', value)}
            >
              <SelectTrigger id="service-agreement" className="h-11 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={NONE}>{tCommon('none')}</SelectItem>
                {options.billing_agreements.map((agreement) => (
                  <SelectItem key={agreement.id} value={String(agreement.id)}>
                    {agreement.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field
            id="service-subscription"
            label={t('subscriptionId')}
            error={errors.subscription_id}
          >
            <Input
              id="service-subscription"
              value={values.subscription_id}
              onChange={(event) => set('subscription_id', event.target.value)}
              className="h-11 font-mono"
            />
          </Field>
        </div>
      )}

      <div className="grid gap-2 sm:grid-cols-2">
        {editing ? (
          <ToggleRow label={t('recalculate')} hint={t('recalculateHint')}>
            <Switch
              checked={flags.recalculate_price}
              onCheckedChange={(on) =>
                setFlags((current) => ({ ...current, recalculate_price: on }))
              }
            />
          </ToggleRow>
        ) : (
          <>
            <ToggleRow label={t('createInvoice')} hint={t('createInvoiceHint')}>
              <Switch
                checked={flags.create_invoice}
                onCheckedChange={(on) =>
                  setFlags((current) => ({ ...current, create_invoice: on }))
                }
              />
            </ToggleRow>
            {flags.create_invoice && (
              <ToggleRow label={t('emailInvoice')}>
                <Switch
                  checked={flags.send_email}
                  onCheckedChange={(on) =>
                    setFlags((current) => ({ ...current, send_email: on }))
                  }
                />
              </ToggleRow>
            )}
            {product?.has_server && values.status === 'active' && (
              <>
                <ToggleRow label={t('provision')} hint={t('provisionHint')}>
                  <Switch
                    checked={flags.provision}
                    onCheckedChange={(on) =>
                      setFlags((current) => ({ ...current, provision: on }))
                    }
                  />
                </ToggleRow>
                {flags.provision && (
                  <ToggleRow label={tServices('notify')}>
                    <Switch
                      checked={flags.notify}
                      onCheckedChange={(on) =>
                        setFlags((current) => ({ ...current, notify: on }))
                      }
                    />
                  </ToggleRow>
                )}
              </>
            )}
          </>
        )}
      </div>

      {editing && (
        <p className="text-sm text-muted-foreground">
          {tServices('editDescription')}
        </p>
      )}

      <Button
        type="submit"
        className="h-11 rounded-full sm:w-auto sm:justify-self-end sm:px-8"
        disabled={pending || (editing && !dirty)}
      >
        {pending && <Spinner />}
        {editing ? tCommon('save') : t('createService')}
      </Button>
    </form>
  )
}
