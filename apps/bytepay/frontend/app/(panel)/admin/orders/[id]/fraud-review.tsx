'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type { FraudDecision } from '@/packages/core/types/admin'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/packages/ui/components/ui/alert-dialog'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Ban, ShieldCheck, ShieldX } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { showRefundSummary } from '../../_components/refund-toast'
import { reviewOrderAction } from '../actions'

function Decision({
  orderId,
  decision,
  icon,
  paid,
}: {
  orderId: number
  decision: FraudDecision
  icon: React.ReactNode
  paid: boolean
}) {
  const t = useTranslations('admin.orders.fraud')
  const tRefunds = useTranslations('admin.refunds')
  const tCommon = useTranslations('common')
  const router = useRouter()
  const [refund, setRefund] = useState(true)
  const [pending, start] = useTransition()
  const rejecting = decision !== 'approve'

  const run = () =>
    start(async () => {
      const result = await reviewOrderAction(orderId, decision, refund)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      if (rejecting && result.data && paid) {
        showRefundSummary(result.data, tRefunds)
      } else {
        toast.success(rejecting ? t('rejected') : t('approved'))
      }
      router.refresh()
    })

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button
          variant="outline"
          className={
            rejecting
              ? 'rounded-full text-destructive hover:text-destructive'
              : 'rounded-full'
          }
          disabled={pending}
        >
          {pending ? <Spinner /> : icon}
          {t(decision)}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t(`${decision}Title`)}</AlertDialogTitle>
          <AlertDialogDescription>
            {t(`${decision}Confirm`)}
          </AlertDialogDescription>
        </AlertDialogHeader>
        {rejecting && paid && (
          <div className="flex items-start gap-2">
            <Checkbox
              id={`refund-${decision}`}
              checked={refund}
              onCheckedChange={(on) => setRefund(on === true)}
              className="mt-0.5"
            />
            <Label
              htmlFor={`refund-${decision}`}
              className="grid gap-0.5 font-normal"
            >
              <span className="font-medium">{t('refundPayments')}</span>
              <span className="text-xs text-muted-foreground">
                {t('refundPaymentsHint')}
              </span>
            </Label>
          </div>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction
            onClick={run}
            className={
              rejecting
                ? 'bg-destructive text-white hover:bg-destructive/90'
                : undefined
            }
          >
            {t(decision)}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

export function FraudReview({
  orderId,
  paid,
}: {
  orderId: number
  paid: boolean
}) {
  return (
    <div className="flex flex-wrap gap-2">
      <Decision
        orderId={orderId}
        decision="approve"
        icon={<ShieldCheck className="size-4" />}
        paid={paid}
      />
      <Decision
        orderId={orderId}
        decision="reject"
        icon={<ShieldX className="size-4" />}
        paid={paid}
      />
      <Decision
        orderId={orderId}
        decision="blacklist"
        icon={<Ban className="size-4" />}
        paid={paid}
      />
    </div>
  )
}
