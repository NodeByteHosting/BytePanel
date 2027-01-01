'use client'

import { useTransition } from 'react'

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
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { closeTicketAction } from '../actions'

export function CloseTicketButton({ ticketId }: { ticketId: number }) {
  const t = useTranslations('tickets')
  const [pending, startTransition] = useTransition()

  const close = () =>
    startTransition(async () => {
      try {
        await closeTicketAction(ticketId)
        toast.success(t('closed'))
      } catch {
        toast.error(t('closeFailed'))
      }
    })

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button variant="outline" className="rounded-full" disabled={pending}>
          {t('close')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('closeTitle')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('closeDescription')}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('keepOpen')}</AlertDialogCancel>
          <AlertDialogAction onClick={close}>{t('close')}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
