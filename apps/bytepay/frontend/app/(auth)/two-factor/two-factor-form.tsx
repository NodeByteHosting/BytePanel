'use client'

import { useActionState, useRef } from 'react'

import Link from 'next/link'

import { initialFormState } from '@/packages/core/lib/form-state'
import {
  FieldErrorText,
  FormAlert,
  SubmitButton,
} from '@/packages/ui/components/auth/form'
import {
  InputOTP,
  InputOTPGroup,
  InputOTPSeparator,
  InputOTPSlot,
} from '@/packages/ui/components/ui/input-otp'
import { Label } from '@/packages/ui/components/ui/label'
import { REGEXP_ONLY_DIGITS } from 'input-otp'
import { useTranslations } from 'next-intl'

import { twoFactorAction } from '../actions'

export function TwoFactorForm() {
  const t = useTranslations('auth.twoFactor')
  const [state, action] = useActionState(twoFactorAction, initialFormState)
  const form = useRef<HTMLFormElement>(null)

  return (
    <form ref={form} action={action} className="grid gap-6">
      <FormAlert state={state} />

      <div className="grid gap-3">
        <Label htmlFor="code" className="sr-only">
          {t('code')}
        </Label>
        <InputOTP
          id="code"
          name="code"
          maxLength={6}
          pattern={REGEXP_ONLY_DIGITS}
          autoComplete="one-time-code"
          inputMode="numeric"
          autoFocus
          // Submit as soon as the sixth digit is entered
          onComplete={() => form.current?.requestSubmit()}
          containerClassName="justify-center"
        >
          <InputOTPGroup>
            {[0, 1, 2].map((i) => (
              <InputOTPSlot
                key={i}
                index={i}
                className="size-11 text-lg min-[400px]:size-12"
              />
            ))}
          </InputOTPGroup>
          <InputOTPSeparator />
          <InputOTPGroup>
            {[3, 4, 5].map((i) => (
              <InputOTPSlot
                key={i}
                index={i}
                className="size-11 text-lg min-[400px]:size-12"
              />
            ))}
          </InputOTPGroup>
        </InputOTP>
        <div className="text-center">
          <FieldErrorText state={state} name="code" />
        </div>
      </div>

      <SubmitButton>{t('submit')}</SubmitButton>

      <p className="text-center text-sm">
        <Link
          href="/login"
          className="text-muted-foreground hover:text-foreground hover:underline"
        >
          {t('useDifferentAccount')}
        </Link>
      </p>
    </form>
  )
}
