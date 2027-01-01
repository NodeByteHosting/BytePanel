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
import { Download } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { installExtensionAction } from '../../config-actions'

export function InstallButton({
  extension,
  name,
}: {
  extension: string
  name: string
}) {
  const t = useTranslations('admin.extensions')
  const tCommon = useTranslations('common')
  const router = useRouter()
  const [pending, start] = useTransition()

  const install = () =>
    start(async () => {
      const result = await installExtensionAction(extension)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('installed', { name }))
      router.push(`/admin/extensions/${result.data.id}`)
    })

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          className="mt-auto self-start rounded-full"
          disabled={pending}
        >
          {pending ? <Spinner /> : <Download className="size-3.5" />}
          {t('install')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('installTitle', { name })}</AlertDialogTitle>
          <AlertDialogDescription>{t('installHint')}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction onClick={install}>
            {t('install')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
