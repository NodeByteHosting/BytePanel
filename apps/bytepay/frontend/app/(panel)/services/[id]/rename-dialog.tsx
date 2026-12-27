'use client'

import { useActionState, useState } from 'react'

import {
  type FormState,
  initialFormState,
} from '@/packages/core/lib/form-state'
import {
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import { Pencil } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { renameServiceAction } from '../actions'

export function RenameServiceDialog({
  serviceId,
  label,
}: {
  serviceId: number
  label: string
}) {
  const t = useTranslations()
  const [open, setOpen] = useState(false)
  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await renameServiceAction(serviceId, previous, formData)
      // Close once the rename has been saved
      if (result.success) setOpen(false)
      return result
    },
    initialFormState
  )

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" className="rounded-full">
          <Pencil />
          {t('services.detail.editLabel')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form action={action} className="grid gap-5">
          <DialogHeader>
            <DialogTitle>{t('services.detail.labelTitle')}</DialogTitle>
            <DialogDescription>
              {t('services.detail.labelDescription')}
            </DialogDescription>
          </DialogHeader>
          <FormAlert state={{ error: state.error }} />
          <TextField
            name="label"
            label={t('services.detail.labelTitle')}
            state={state}
            defaultValue={label}
            placeholder={t('services.detail.labelPlaceholder')}
            maxLength={255}
            autoFocus
          />
          <DialogFooter className="gap-2">
            <Button
              type="button"
              variant="ghost"
              className="rounded-full"
              onClick={() => setOpen(false)}
            >
              {t('common.cancel')}
            </Button>
            <SubmitButton className="w-auto px-6">
              {t('common.save')}
            </SubmitButton>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
