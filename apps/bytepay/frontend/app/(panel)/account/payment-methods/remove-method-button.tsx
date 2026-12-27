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

import { removePaymentMethodAction } from '../billing-actions'

export function RemoveMethodButton({ id, name }: { id: string; name: string }) {
  const t = useTranslations('account.paymentMethods')
  const tCommon = useTranslations('common')
  const router = useRouter()
  const [pending, startTransition] = useTransition()

  const remove = () =>
    startTransition(async () => {
      const result = await removePaymentMethodAction(id)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('removed'))
      router.refresh()
    })

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          className="rounded-full"
          disabled={pending}
        >
          {pending && <Spinner />}
          {t('remove')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('removeTitle', { name })}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('removeDescription')}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction
            onClick={remove}
            className="bg-destructive text-white hover:bg-destructive/90"
          >
            {t('remove')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
