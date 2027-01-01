'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import { Label } from '@/packages/ui/components/ui/label'
import {
  RadioGroup,
  RadioGroupItem,
} from '@/packages/ui/components/ui/radio-group'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { Ban, Undo2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import {
  cancelServiceAction,
  withdrawCancellationAction,
} from '../../system-actions'

export function CancelServiceButton({ serviceId }: { serviceId: number }) {
  const t = useTranslations('admin.cancellations')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [type, setType] = useState<'end_of_period' | 'immediate'>(
    'end_of_period'
  )
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pending, start] = useTransition()

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await cancelServiceAction(serviceId, { type, reason })
      if (!result.ok) {
        setError(Object.values(result.fieldErrors)[0] ?? result.error)
        return
      }
      toast.success(result.message)
      setOpen(false)
      router.refresh()
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" className="rounded-full text-destructive">
          <Ban className="size-4" />
          {t('cancelService')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t('cancelService')}</DialogTitle>
          <DialogDescription>{t('cancelHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="grid gap-4">
          <RadioGroup
            value={type}
            onValueChange={(value) =>
              setType(value as 'end_of_period' | 'immediate')
            }
            className="grid gap-2"
          >
            {(['end_of_period', 'immediate'] as const).map((option) => (
              <Label
                key={option}
                htmlFor={`cancel-${option}`}
                className={cn(
                  'flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 font-normal',
                  type === option
                    ? option === 'immediate'
                      ? 'border-destructive/60 bg-destructive/5'
                      : 'border-primary/60 bg-primary/5'
                    : 'border-border/60'
                )}
              >
                <RadioGroupItem
                  id={`cancel-${option}`}
                  value={option}
                  className="mt-0.5"
                />
                <span>
                  <span className="block font-medium">
                    {t(`types.${option}`)}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {t(`typeHints.${option}`)}
                  </span>
                </span>
              </Label>
            ))}
          </RadioGroup>
          <div className="grid gap-2">
            <Label htmlFor="cancel-reason">{t('reason')}</Label>
            <Textarea
              id="cancel-reason"
              value={reason}
              maxLength={255}
              rows={3}
              onChange={(event) => setReason(event.target.value)}
            />
          </div>
          {error && <p className="text-sm text-destructive">{error}</p>}
          <Button
            type="submit"
            variant={type === 'immediate' ? 'destructive' : 'default'}
            className="h-11 rounded-full"
            disabled={pending}
          >
            {pending && <Spinner />}
            {type === 'immediate' ? t('cancelNow') : t('cancelLater')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function WithdrawCancellationButton({
  cancellationId,
  serviceId,
}: {
  cancellationId: number
  serviceId?: number
}) {
  const t = useTranslations('admin.cancellations')
  const router = useRouter()
  const [pending, start] = useTransition()

  const withdraw = () =>
    start(async () => {
      const result = await withdrawCancellationAction(cancellationId, serviceId)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('withdrawn'))
      router.refresh()
    })

  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="rounded-full"
      onClick={withdraw}
      disabled={pending}
    >
      {pending ? <Spinner /> : <Undo2 className="size-3.5" />}
      {t('withdraw')}
    </Button>
  )
}
