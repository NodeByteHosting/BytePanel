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
import { AttachmentInput } from '@/packages/ui/components/panel/attachment-input'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { useTranslations } from 'next-intl'

import { replyTicketAction } from '../actions'

interface ReplyFormProps {
  ticketId: number
  closed: boolean
  maxAttachments: number
  maxKb: number
}

export function ReplyForm({
  ticketId,
  closed,
  maxAttachments,
  maxKb,
}: ReplyFormProps) {
  const t = useTranslations('tickets')
  // Remount the form after a successful reply to clear the message and attachments
  const [formKey, setFormKey] = useState(0)
  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await replyTicketAction(ticketId, previous, formData)
      if (result.success) setFormKey((key) => key + 1)
      return result
    },
    initialFormState
  )

  return (
    <form
      key={formKey}
      action={action}
      className="grid gap-4 rounded-xl border border-border/60 bg-card/60 p-5"
    >
      <h2 className="font-semibold">{t('reply')}</h2>
      {closed && (
        <p className="text-sm text-muted-foreground">{t('closedNotice')}</p>
      )}
      <FormAlert state={{ error: state.error }} />
      <Textarea
        name="message"
        rows={5}
        defaultValue={state.success ? '' : state.values?.message}
        placeholder={t('form.messagePlaceholder')}
        aria-label={t('reply')}
        required
      />
      <FieldErrorText state={state} name="message" />
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <AttachmentInput
          max={maxAttachments}
          maxKb={maxKb}
          error={state.fieldErrors?.attachments}
        />
        <SubmitButton className="w-auto shrink-0 px-8">
          {t('send')}
        </SubmitButton>
      </div>
    </form>
  )
}
