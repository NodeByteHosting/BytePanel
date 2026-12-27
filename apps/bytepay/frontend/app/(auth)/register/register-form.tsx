'use client'

import { useActionState } from 'react'

import Link from 'next/link'

import { useTranslations } from 'next-intl'

import { Captcha } from '@/packages/ui/components/auth/captcha'
import { CustomPropertyInput } from '@/packages/ui/components/auth/custom-property-input'
import { FieldErrorText, FormAlert, SubmitButton, TextField } from '@/packages/ui/components/auth/form'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Label } from '@/packages/ui/components/ui/label'
import { initialFormState } from '@/packages/core/lib/form-state'
import type { CustomPropertyField, PanelConfig } from '@/packages/core/types/api'

import { registerAction } from '../actions'

interface RegisterFormProps {
  captcha: PanelConfig['captcha']
  tosUrl: string | null
  properties: CustomPropertyField[]
  next: string | null
}

export function RegisterForm({ captcha, tosUrl, properties, next }: RegisterFormProps) {
  const t = useTranslations()
  const [state, action] = useActionState(registerAction, initialFormState)

  return (
    <form action={action} className="grid gap-5">
      <FormAlert state={state} />
      {next && <input type="hidden" name="next" value={next} />}

      <div className="grid gap-5 sm:grid-cols-2">
        <TextField name="first_name" label={t('common.firstName')} state={state} autoComplete="given-name" required autoFocus />
        <TextField name="last_name" label={t('common.lastName')} state={state} autoComplete="family-name" required />
      </div>
      <TextField name="email" type="email" label={t('common.email')} state={state} autoComplete="email" required />
      <TextField
        name="password"
        type="password"
        label={t('common.password')}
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

      {properties.map((property) => (
        <CustomPropertyInput key={property.key} property={property} state={state} />
      ))}

      {tosUrl && (
        <div className="grid gap-1">
          <div className="flex items-center gap-2">
            <Checkbox id="tos" name="tos" required />
            <Label htmlFor="tos" className="font-normal text-muted-foreground">
              {t.rich('auth.register.tos', {
                link: (chunks) => (
                  <a href={tosUrl} target="_blank" rel="noreferrer" className="text-primary hover:underline">
                    {chunks}
                  </a>
                ),
              })}
            </Label>
          </div>
          <FieldErrorText state={state} name="tos" />
        </div>
      )}

      {captcha && <Captcha provider={captcha.provider} siteKey={captcha.site_key} />}
      <FieldErrorText state={state} name="captcha" />

      <SubmitButton>{t('auth.register.submit')}</SubmitButton>

      <p className="text-center text-sm text-muted-foreground">
        {t('auth.register.haveAccount')}{' '}
        <Link href={next ? `/login?next=${encodeURIComponent(next)}` : '/login'} className="font-medium text-primary hover:underline">
          {t('auth.register.login')}
        </Link>
      </p>
    </form>
  )
}
