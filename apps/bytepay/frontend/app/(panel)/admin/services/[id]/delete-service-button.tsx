'use client'

import { useState, useTransition } from 'react'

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
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Trash2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { deleteServiceAction } from '../../manage-actions'

export function DeleteServiceButton({
  serviceId,
  canTerminate,
}: {
  serviceId: number
  canTerminate: boolean
}) {
  const t = useTranslations('admin.manage')
  const tAdmin = useTranslations('admin.common')
  const tCommon = useTranslations('common')
  const router = useRouter()
  const [terminate, setTerminate] = useState(canTerminate)
  const [pending, start] = useTransition()

  const remove = () =>
    start(async () => {
      const result = await deleteServiceAction(
        serviceId,
        canTerminate && terminate
      )
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      if (result.data.note) toast.warning(result.data.note)
      else toast.success(tAdmin('deleted'))
      router.push('/admin/services')
    })

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button
          variant="outline"
          className="rounded-full text-destructive hover:text-destructive"
          disabled={pending}
        >
          {pending ? <Spinner /> : <Trash2 className="size-4" />}
          {tAdmin('delete')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('deleteServiceTitle')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('deleteServiceConfirm')}
          </AlertDialogDescription>
        </AlertDialogHeader>
        {canTerminate && (
          <div className="flex items-center gap-2">
            <Checkbox
              id="delete-terminate"
              checked={terminate}
              onCheckedChange={(on) => setTerminate(on === true)}
            />
            <Label htmlFor="delete-terminate" className="font-normal">
              {t('alsoTerminate')}
            </Label>
          </div>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction
            onClick={remove}
            className="bg-destructive text-white hover:bg-destructive/90"
          >
            {tAdmin('delete')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
