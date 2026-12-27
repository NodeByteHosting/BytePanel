'use client'

import { useActionState } from 'react'

import { useTranslations } from 'next-intl'

import { Captcha } from '@/packages/ui/components/auth/captcha'
import { FieldErrorText, FormAlert, SubmitButton, TextField } from '@/packages/ui/components/auth/form'
import { initialFormState } from '@/packages/core/lib/form-state'
import type { PanelConfig } from '@/packages/core/types/api'

import { resetPasswordAction } from '../actions'

interface ResetPasswordFormProps {
  token: string
  email: string
  captcha: PanelConfig['captcha']
}

export function ResetPasswordForm({ token, email, captcha }: ResetPasswordFormProps) {
  const t = useTranslations()
  const [state, action] = useActionState(resetPasswordAction, initialFormState)

  return (
    <form action={action} className="grid gap-5">
      <FormAlert state={state} />
      <input type="hidden" name="token" value={token} />

      <TextField name="email" type="email" label={t('common.email')} state={state} defaultValue={email} readOnly />
      <TextField
        name="password"
        type="password"
        label={t('auth.reset.newPassword')}
        state={state}
        autoComplete="new-password"
        required
        autoFocus
      />
      <TextField
        name="password_confirmation"
        type="password"
        label={t('common.confirmPassword')}
        state={state}
        autoComplete="new-password"
        required
      />

      {captcha && <Captcha provider={captcha.provider} siteKey={captcha.site_key} />}
      <FieldErrorText state={state} name="captcha" />

      <SubmitButton>{t('auth.reset.submit')}</SubmitButton>
    </form>
  )
}
