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
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cancelInvoiceAction } from '../../actions'

export function CancelInvoiceButton({ invoiceId }: { invoiceId: number }) {
  const t = useTranslations('admin.invoices')
  const tCommon = useTranslations('common')
  const router = useRouter()
  const [pending, startTransition] = useTransition()

  const cancel = () =>
    startTransition(async () => {
      const result = await cancelInvoiceAction(invoiceId)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('cancelled'))
      router.refresh()
    })

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button
          variant="outline"
          className="rounded-full text-destructive hover:text-destructive"
          disabled={pending}
        >
          {pending && <Spinner />}
          {t('cancel')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('cancel')}</AlertDialogTitle>
          <AlertDialogDescription>{t('cancelConfirm')}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction
            onClick={cancel}
            className="bg-destructive text-white hover:bg-destructive/90"
          >
            {t('cancel')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
