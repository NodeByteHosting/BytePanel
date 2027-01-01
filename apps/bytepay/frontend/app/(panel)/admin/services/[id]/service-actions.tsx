'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type {
  AdminServiceAction,
  AdminServiceDetail,
} from '@/packages/core/types/admin'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/packages/ui/components/ui/alert-dialog'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { serviceAction } from '../../actions'

const AVAILABLE: Record<AdminServiceDetail['status'], AdminServiceAction[]> = {
  pending: ['create', 'terminate'],
  active: ['suspend', 'terminate'],
  suspended: ['unsuspend', 'terminate'],
  cancelled: ['create'],
}

const DANGER: AdminServiceAction[] = ['suspend', 'terminate']

export function ServiceActions({ service }: { service: AdminServiceDetail }) {
  const t = useTranslations('admin.services')
  const tCommon = useTranslations('common')
  const tStatus = useTranslations('status.service')
  const router = useRouter()
  const [pending, startTransition] = useTransition()
  const [confirming, setConfirming] = useState<AdminServiceAction | null>(null)
  const [notify, setNotify] = useState(false)

  const actions = AVAILABLE[service.status].filter((action) =>
    service.actions.includes(action)
  )

  const run = (action: AdminServiceAction) =>
    startTransition(async () => {
      const result = await serviceAction(
        service.id,
        action,
        notify && action !== 'unsuspend'
      )
      setConfirming(null)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(
        t('done', { status: tStatus(result.data.status).toLowerCase() }),
        { description: result.data.note ?? undefined }
      )
      router.refresh()
    })

  if (actions.length === 0) return null

  return (
    <div className="grid gap-3">
      <p className="text-sm text-muted-foreground">{t('actionsDescription')}</p>
      <div className="flex flex-wrap gap-2">
        {actions.map((action) => (
          <Button
            key={action}
            variant={DANGER.includes(action) ? 'outline' : 'default'}
            className={
              DANGER.includes(action)
                ? 'rounded-full text-destructive hover:text-destructive'
                : 'rounded-full'
            }
            disabled={pending}
            onClick={() => setConfirming(action)}
          >
            {pending && confirming === action && <Spinner />}
            {t(`action.${action}`)}
          </Button>
        ))}
      </div>

      <AlertDialog
        open={confirming !== null}
        onOpenChange={(open) => !open && !pending && setConfirming(null)}
      >
        <AlertDialogContent>
          {confirming && (
            <>
              <AlertDialogHeader>
                <AlertDialogTitle>{t(`action.${confirming}`)}</AlertDialogTitle>
                <AlertDialogDescription>
                  {t(`confirm.${confirming}`)}
                </AlertDialogDescription>
              </AlertDialogHeader>
              {confirming !== 'unsuspend' && (
                <div className="flex items-center gap-2">
                  <Checkbox
                    id="notify"
                    checked={notify}
                    onCheckedChange={(value) => setNotify(value === true)}
                  />
                  <Label htmlFor="notify" className="font-normal">
                    {t('notify')}
                  </Label>
                </div>
              )}
              <AlertDialogFooter>
                <AlertDialogCancel disabled={pending}>
                  {tCommon('cancel')}
                </AlertDialogCancel>
                <AlertDialogAction
                  disabled={pending}
                  onClick={(event) => {
                    event.preventDefault()
                    run(confirming)
                  }}
                  className={
                    DANGER.includes(confirming)
                      ? 'bg-destructive text-white hover:bg-destructive/90'
                      : undefined
                  }
                >
                  {pending && <Spinner />}
                  {t(`action.${confirming}`)}
                </AlertDialogAction>
              </AlertDialogFooter>
            </>
          )}
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
