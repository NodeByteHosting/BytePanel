'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type {
  PaymentMethodSetupAction,
  PaymentMethodsData,
} from '@/packages/core/types/api'
import { GatewayIcon } from '@/packages/ui/components/panel/payments/pay-dialog'
import { StripeSetup } from '@/packages/ui/components/panel/payments/stripe-payment'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/packages/ui/components/ui/dialog'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import {
  confirmPaymentMethodAction,
  startPaymentMethodSetupAction,
} from '../billing-actions'

type Gateway = PaymentMethodsData['gateways'][number]
type StripeSetupAction = Extract<
  PaymentMethodSetupAction,
  { type: 'stripe_setup' }
>

export function AddMethodDialog({ gateways }: { gateways: Gateway[] }) {
  const t = useTranslations('account.paymentMethods')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [setup, setSetup] = useState<{
    gatewayId: number
    action: StripeSetupAction
  } | null>(null)
  const [pendingGateway, setPendingGateway] = useState<number | null>(null)
  const [, startTransition] = useTransition()

  const start = (gateway: Gateway) => {
    setPendingGateway(gateway.id)
    startTransition(async () => {
      const result = await startPaymentMethodSetupAction(gateway.id)
      if (!result.ok) {
        toast.error(result.error)
        setPendingGateway(null)
        return
      }
      if (result.data.type === 'redirect') {
        window.location.assign(result.data.url)
        return
      }
      setSetup({ gatewayId: gateway.id, action: result.data })
      setPendingGateway(null)
    })
  }

  const openDialog = (next: boolean) => {
    setOpen(next)
    if (!next) {
      setSetup(null)
      setPendingGateway(null)
    } else if (gateways.length === 1) {
      start(gateways[0])
    }
  }

  const completed = async (gatewayId: number, setupIntentId: string) => {
    const result = await confirmPaymentMethodAction(gatewayId, setupIntentId)
    if (!result.ok) {
      toast.error(result.error)
      return
    }
    toast.success(t('returnAdded'))
    openDialog(false)
    router.refresh()
  }

  return (
    <Dialog open={open} onOpenChange={openDialog}>
      <Button
        className="rounded-full"
        onClick={() => openDialog(true)}
        disabled={gateways.length === 0}
      >
        <Plus />
        {t('add')}
      </Button>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('addTitle')}</DialogTitle>
          {!setup && (
            <DialogDescription>{t('addDescription')}</DialogDescription>
          )}
        </DialogHeader>

        {setup ? (
          <StripeSetup
            clientSecret={setup.action.client_secret}
            publishableKey={setup.action.publishable_key}
            returnUrl={setup.action.return_url}
            onCompleted={(id) => completed(setup.gatewayId, id)}
          />
        ) : (
          <div className="grid gap-2">
            {gateways.map((gateway) => (
              <button
                key={gateway.id}
                type="button"
                onClick={() => start(gateway)}
                disabled={pendingGateway !== null}
                className="flex items-center gap-3 rounded-xl border border-border/60 bg-background/40 p-4 text-left transition-colors hover:border-primary/50 hover:bg-primary/5 disabled:opacity-60"
              >
                <span className="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-muted/60">
                  <GatewayIcon icon={gateway.icon} name={gateway.name} />
                </span>
                <span className="flex-1 font-medium">{gateway.name}</span>
                {pendingGateway === gateway.id && <Spinner />}
              </button>
            ))}
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
