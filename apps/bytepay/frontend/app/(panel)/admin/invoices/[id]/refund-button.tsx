'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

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
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Undo2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { showRefundSummary } from '../../_components/refund-toast'
import { refundInvoiceAction } from '../../orders/actions'

export function RefundInvoiceButton({ invoiceId }: { invoiceId: number }) {
  const t = useTranslations('admin.refunds')
  const tCommon = useTranslations('common')
  const router = useRouter()
  const [pending, start] = useTransition()

  const run = () =>
    start(async () => {
      const result = await refundInvoiceAction(invoiceId)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      showRefundSummary(result.data, t)
      router.refresh()
    })

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button variant="outline" className="rounded-full" disabled={pending}>
          {pending ? <Spinner /> : <Undo2 className="size-4" />}
          {t('refund')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('title')}</AlertDialogTitle>
          <AlertDialogDescription>{t('confirm')}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction
            onClick={run}
            className="bg-destructive text-white hover:bg-destructive/90"
          >
            {t('refund')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
