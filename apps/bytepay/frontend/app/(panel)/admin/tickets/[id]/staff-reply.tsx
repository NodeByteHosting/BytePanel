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

import { replyTicketAction } from '../../actions'

export function StaffReply({ ticketId }: { ticketId: number }) {
  const t = useTranslations('admin.tickets')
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
      className="grid gap-4 rounded-xl border border-primary/30 bg-card/60 p-5"
    >
      <h2 className="font-semibold">{t('reply')}</h2>
      <FormAlert state={{ error: state.error }} />
      <Textarea
        name="message"
        rows={6}
        defaultValue={state.success ? '' : state.values?.message}
        placeholder={t('replyPlaceholder')}
        aria-label={t('reply')}
        required
      />
      <FieldErrorText state={state} name="message" />
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <AttachmentInput
          max={5}
          maxKb={10240}
          error={state.fieldErrors?.attachments}
        />
        <div className="flex shrink-0 gap-2">
          <SubmitButton
            name="intent"
            value="close"
            variant="outline"
            className="w-auto px-5"
          >
            {t('sendAndClose')}
          </SubmitButton>
          <SubmitButton name="intent" value="reply" className="w-auto px-6">
            {t('send')}
          </SubmitButton>
        </div>
      </div>
    </form>
  )
}
