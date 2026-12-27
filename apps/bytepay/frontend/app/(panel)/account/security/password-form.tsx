'use client'

import { useActionState, useRef } from 'react'

import {
  type FormState,
  initialFormState,
} from '@/packages/core/lib/form-state'
import {
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { useTranslations } from 'next-intl'

import { changePasswordAction } from './actions'

export function PasswordForm() {
  const t = useTranslations()
  const form = useRef<HTMLFormElement>(null)
  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await changePasswordAction(previous, formData)
      if (result.success) form.current?.reset()
      return result
    },
    initialFormState
  )

  return (
    <SectionCard
      title={t('security.password.title')}
      description={t('security.password.description')}
    >
      <form ref={form} action={action} className="grid gap-5">
        <FormAlert state={state} />
        <TextField
          name="current_password"
          type="password"
          label={t('security.password.current')}
          state={state}
          autoComplete="current-password"
          required
        />
        <div className="grid items-start gap-5 sm:grid-cols-2">
          <TextField
            name="password"
            type="password"
            label={t('auth.reset.newPassword')}
            state={state}
            autoComplete="new-password"
            hint={t('auth.register.passwordHint')}
            required
          />
          <TextField
            name="password_confirmation"
            type="password"
            label={t('common.confirmPassword')}
            state={state}
            autoComplete="new-password"
            required
          />
        </div>
        <div className="flex justify-end">
          <SubmitButton className="w-auto px-8">
            {t('security.password.submit')}
          </SubmitButton>
        </div>
      </form>
    </SectionCard>
  )
}
