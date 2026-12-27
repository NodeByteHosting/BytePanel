'use client'

import { useActionState, useState } from 'react'

import {
  type FormState,
  initialFormState,
} from '@/packages/core/lib/form-state'
import {
  FieldErrorText,
  FormAlert,
  SubmitButton,
} from '@/packages/ui/components/auth/form'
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
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cancelServiceAction } from '../actions'

export function CancelServiceDialog({
  serviceId,
  renewsOn,
}: {
  serviceId: number
  renewsOn: string | null
}) {
  const t = useTranslations('services.cancel')
  const [open, setOpen] = useState(false)
  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await cancelServiceAction(serviceId, previous, formData)
      if (result.success) {
        toast.success(result.success)
        setOpen(false)
      }
      return result
    },
    initialFormState
  )

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button
          variant="outline"
          className="justify-start text-destructive hover:text-destructive"
        >
          {t('button')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('title')}</DialogTitle>
          <DialogDescription>{t('description')}</DialogDescription>
        </DialogHeader>
        <form action={action} className="grid gap-5">
          <FormAlert state={{ error: state.error }} />
          <RadioGroup
            name="type"
            defaultValue={state.values?.type || 'end_of_period'}
            className="grid gap-2"
          >
            <Label
              htmlFor="cancel-end"
              className="flex cursor-pointer items-start gap-3 rounded-xl border border-border/70 p-3.5 font-normal has-[:checked]:border-primary"
            >
              <RadioGroupItem
                id="cancel-end"
                value="end_of_period"
                className="mt-0.5"
              />
              <span>
                <span className="block font-medium">{t('endOfPeriod')}</span>
                <span className="text-sm text-muted-foreground">
                  {renewsOn
                    ? t('endOfPeriodHint', { date: renewsOn })
                    : t('endOfPeriodHintNoDate')}
                </span>
              </span>
            </Label>
            <Label
              htmlFor="cancel-now"
              className="flex cursor-pointer items-start gap-3 rounded-xl border border-border/70 p-3.5 font-normal has-[:checked]:border-destructive"
            >
              <RadioGroupItem
                id="cancel-now"
                value="immediate"
                className="mt-0.5"
              />
              <span>
                <span className="block font-medium">{t('immediate')}</span>
                <span className="text-sm text-muted-foreground">
                  {t('immediateHint')}
                </span>
              </span>
            </Label>
          </RadioGroup>
          <div className="grid gap-2">
            <Label htmlFor="reason">{t('reason')}</Label>
            <Textarea
              id="reason"
              name="reason"
              rows={3}
              defaultValue={state.values?.reason}
              required
              maxLength={2000}
            />
            <FieldErrorText state={state} name="reason" />
          </div>
          <SubmitButton variant="destructive">{t('confirm')}</SubmitButton>
        </form>
      </DialogContent>
    </Dialog>
  )
}
