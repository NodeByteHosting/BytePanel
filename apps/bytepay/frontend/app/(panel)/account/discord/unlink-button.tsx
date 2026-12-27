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

import { unlinkDiscordAction } from './actions'

export function UnlinkDiscordButton() {
  const t = useTranslations('account.discord')
  const tCommon = useTranslations('common')
  const router = useRouter()
  const [pending, start] = useTransition()

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button variant="outline" className="rounded-full" disabled={pending}>
          {pending && <Spinner />}
          {t('unlink')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('unlinkTitle')}</AlertDialogTitle>
          <AlertDialogDescription>{t('unlinkConfirm')}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction
            onClick={() =>
              start(async () => {
                const result = await unlinkDiscordAction()
                if (!result.ok) return void toast.error(t('errors.failed'))
                toast.success(t('unlinked'))
                router.replace('/account/discord')
              })
            }
          >
            {t('unlink')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
