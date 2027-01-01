'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { CreditCard, Wallet } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { confirmPaymentAction, payInvoiceAction, type PayRequest } from '@/app/(panel)/invoices/actions'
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
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { cn } from '@/lib/utils'
import type { PaymentAction, PaymentOptions } from '@/packages/core/types/api'

import { StripePayment } from './stripe-payment'

type Choice = { key: string; request: PayRequest }

interface PayDialogProps {
  invoiceId: number
  amount: string
  options: PaymentOptions
  /** Open immediately (e.g. straight after checkout). */
  defaultOpen?: boolean
}

function MethodRow({
  selected,
  onSelect,
  icon,
  title,
  subtitle,
}: {
  selected: boolean
  onSelect: () => void
  icon: React.ReactNode
  title: React.ReactNode
  subtitle?: React.ReactNode
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onSelect}
      className={cn(
        'flex w-full items-center gap-3 rounded-xl border p-3.5 text-left transition-colors',
        selected ? 'border-primary bg-primary/5 ring-1 ring-primary' : 'border-border/70 hover:border-border hover:bg-muted/40'
      )}
    >
      <span className="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-muted/60">{icon}</span>
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{title}</span>
        {subtitle && <span className="block truncate text-sm text-muted-foreground">{subtitle}</span>}
      </span>
      <span
        className={cn(
          'flex size-5 shrink-0 items-center justify-center rounded-full border',
          selected ? 'border-primary bg-primary' : 'border-muted-foreground/40'
        )}
      >
        {selected && <span className="size-2 rounded-full bg-primary-foreground" />}
      </span>
    </button>
  )
}

/** Only render icons we can trust as images: embedded data URIs or https URLs. */
export function GatewayIcon({ icon, name }: { icon: string | null; name: string }) {
  if (icon && /^(data:image\/|https:\/\/)/.test(icon)) return <img src={icon} alt="" className="size-full object-cover" />
  return <span className="text-sm font-semibold text-muted-foreground">{name.slice(0, 1)}</span>
}

export function PayDialog({ invoiceId, amount, options, defaultOpen = false }: PayDialogProps) {
  const t = useTranslations('payments')
  const router = useRouter()
  const [open, setOpen] = useState(defaultOpen)
  const [pending, startTransition] = useTransition()
  const [setAsDefault, setSetAsDefault] = useState(false)
  const [stripe, setStripe] = useState<Extract<PaymentAction, { type: 'stripe' }> | null>(null)

  const choices: Choice[] = [
    ...(options.credit ? [{ key: 'credit', request: { method: 'credit' as const } }] : []),
    ...options.saved_methods.map((method) => ({
      key: `saved-${method.id}`,
      request: { method: 'saved' as const, billingAgreementId: method.id },
    })),
    ...options.gateways.map((gateway) => ({
      key: `gateway-${gateway.id}`,
      request: { method: 'gateway' as const, gatewayId: gateway.id },
    })),
  ]
  const [picked, setSelected] = useState<string | null>(null)
  // Options change after a partial credit payment (credit disappears), so fall back to the first one
  const choice = choices.find((c) => c.key === picked) ?? choices[0]
  const selected = choice?.key ?? null

  const reset = (next: boolean) => {
    setOpen(next)
    if (!next) setStripe(null)
  }

  const finished = (message: string) => {
    toast.success(message)
    reset(false)
    router.refresh()
  }

  const pay = () => {
    if (!choice) return

    startTransition(async () => {
      const result = await payInvoiceAction(invoiceId, { ...choice.request, setAsDefault })
      if (!result.ok) {
        toast.error(result.error)
        return
      }

      const data = result.data
      switch (data.status) {
        case 'paid':
          return finished(t('paid'))
        case 'partial':
          return finished(t('partial', { remaining: data.invoice.remaining.formatted }))
        case 'processing':
          // Saved-method charges settle via the gateway; the return handler polls
          reset(false)
          router.push(`/invoices/${invoiceId}?payment=return`)
          return
        case 'action_required':
          if (data.action.type === 'redirect') {
            if (!/^https?:\/\//.test(data.action.url)) {
              toast.error(t('failed'))
              return
            }
            window.location.assign(data.action.url)
            return
          }
          setStripe(data.action)
      }
    })
  }

  const onStripeCompleted = (paymentIntentId: string) => {
    startTransition(async () => {
      await confirmPaymentAction(invoiceId, paymentIntentId)
      reset(false)
      router.push(`/invoices/${invoiceId}?payment=return&payment_intent=${encodeURIComponent(paymentIntentId)}`)
    })
  }

  const showDefaultToggle = options.has_recurring_services && choice?.request.method === 'saved'

  return (
    <Dialog open={open} onOpenChange={reset}>
      <DialogTrigger asChild>
        <Button className="rounded-full px-6">
          <CreditCard />
          {t('payAmount', { amount })}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('title')}</DialogTitle>
          <DialogDescription>{t('description', { amount })}</DialogDescription>
        </DialogHeader>

        {stripe ? (
          <StripePayment
            clientSecret={stripe.client_secret}
            publishableKey={stripe.publishable_key}
            returnUrl={stripe.return_url}
            amount={amount}
            onCompleted={onStripeCompleted}
          />
        ) : choices.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('noMethods')}</p>
        ) : (
          <div className="grid gap-5">
            <div role="radiogroup" aria-label={t('title')} className="grid max-h-[50svh] gap-2 overflow-y-auto">
              {options.credit && (
                <MethodRow
                  selected={selected === 'credit'}
                  onSelect={() => setSelected('credit')}
                  icon={<Wallet className="size-5 text-primary" />}
                  title={t('credit')}
                  subtitle={t('creditAvailable', { amount: options.credit.formatted })}
                />
              )}
              {options.saved_methods.map((method) => (
                <MethodRow
                  key={method.id}
                  selected={selected === `saved-${method.id}`}
                  onSelect={() => setSelected(`saved-${method.id}`)}
                  icon={<CreditCard className="size-5 text-muted-foreground" />}
                  title={method.name}
                  subtitle={[method.gateway, method.expiry && t('expires', { date: method.expiry })].filter(Boolean).join(' · ')}
                />
              ))}
              {options.gateways.map((gateway) => (
                <MethodRow
                  key={gateway.id}
                  selected={selected === `gateway-${gateway.id}`}
                  onSelect={() => setSelected(`gateway-${gateway.id}`)}
                  icon={<GatewayIcon icon={gateway.icon} name={gateway.name} />}
                  title={gateway.name}
                />
              ))}
            </div>

            {showDefaultToggle && (
              <div className="flex items-center justify-between gap-4 rounded-xl border border-border/70 p-3.5">
                <Label htmlFor="set-default" className="font-normal">
                  {t('setAsDefault')}
                </Label>
                <Switch id="set-default" checked={setAsDefault} onCheckedChange={setSetAsDefault} />
              </div>
            )}

            <Button onClick={pay} disabled={!choice || pending} className="h-11 rounded-full">
              {pending && <Spinner />}
              {t('continue')}
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
