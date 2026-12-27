'use client'

import { useActionState } from 'react'

import Link from 'next/link'

import { ArrowLeft } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { Captcha } from '@/packages/ui/components/auth/captcha'
import { FieldErrorText, FormAlert, SubmitButton, TextField } from '@/packages/ui/components/auth/form'
import { initialFormState } from '@/packages/core/lib/form-state'
import type { PanelConfig } from '@/packages/core/types/api'

import { forgotPasswordAction } from '../actions'

export function ForgotPasswordForm({ captcha }: { captcha: PanelConfig['captcha'] }) {
  const t = useTranslations()
  const [state, action] = useActionState(forgotPasswordAction, initialFormState)

  return (
    <form action={action} className="grid gap-5">
      <FormAlert state={state} />

      {!state.success && (
        <>
          <TextField name="email" type="email" label={t('common.email')} state={state} autoComplete="email" required autoFocus />
          {captcha && <Captcha provider={captcha.provider} siteKey={captcha.site_key} />}
          <FieldErrorText state={state} name="captcha" />
          <SubmitButton>{t('auth.forgot.submit')}</SubmitButton>
        </>
      )}

      <Link
        href="/login"
        className="inline-flex items-center justify-center gap-2 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft className="size-4" />
        {t('auth.forgot.backToLogin')}
      </Link>
    </form>
  )
}
