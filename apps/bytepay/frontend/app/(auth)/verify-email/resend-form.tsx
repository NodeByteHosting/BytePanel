'use client'

import { useActionState } from 'react'

import { useTranslations } from 'next-intl'

import { Captcha } from '@/packages/ui/components/auth/captcha'
import { FieldErrorText, FormAlert, SubmitButton } from '@/packages/ui/components/auth/form'
import { Button } from '@/packages/ui/components/ui/button'
import { initialFormState } from '@/packages/core/lib/form-state'
import type { PanelConfig } from '@/packages/core/types/api'

import { logoutAction, resendVerificationAction } from '../actions'

export function ResendVerificationForm({ captcha }: { captcha: PanelConfig['captcha'] }) {
  const t = useTranslations('auth.verify')
  const [state, action] = useActionState(resendVerificationAction, initialFormState)

  return (
    <div className="grid gap-4">
      <form action={action} className="grid gap-5">
        <FormAlert state={state} />
        {captcha && <Captcha provider={captcha.provider} siteKey={captcha.site_key} />}
        <FieldErrorText state={state} name="captcha" />
        <SubmitButton>{t('resend')}</SubmitButton>
      </form>
      <form action={logoutAction}>
        <Button type="submit" variant="ghost" className="h-11 w-full rounded-full text-muted-foreground">
          {t('logout')}
        </Button>
      </form>
    </div>
  )
}
