'use client'

import { useActionState } from 'react'

import Link from 'next/link'

import { AlertCircle, Info } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { Captcha } from '@/packages/ui/components/auth/captcha'
import { FormAlert, SubmitButton, TextField } from '@/packages/ui/components/auth/form'
import { Alert, AlertDescription } from '@/packages/ui/components/ui/alert'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Label } from '@/packages/ui/components/ui/label'
import { initialFormState } from '@/packages/core/lib/form-state'
import type { PanelConfig } from '@/packages/core/types/api'

import { loginAction } from '../actions'

interface LoginFormProps {
  next: string | null
  notice: string | null
  /** Social login failure from the provider callback. */
  error: string | null
  captcha: PanelConfig['captcha']
  registrationEnabled: boolean
}

export function LoginForm({ next, notice, error, captcha, registrationEnabled }: LoginFormProps) {
  const t = useTranslations()
  const [state, action] = useActionState(loginAction, initialFormState)

  return (
    <form action={action} className="grid gap-5">
      {notice && !state.error && (
        <Alert className="border-primary/30 bg-primary/5">
          <Info className="text-primary" />
          <AlertDescription className="text-foreground">{notice}</AlertDescription>
        </Alert>
      )}
      {error && !state.error && (
        <Alert variant="destructive" className="border-destructive/30 bg-destructive/5">
          <AlertCircle />
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <FormAlert state={state} />

      {next && <input type="hidden" name="next" value={next} />}

      <TextField
        name="email"
        type="email"
        label={t('common.email')}
        state={state}
        autoComplete="email"
        required
        autoFocus
      />
      <TextField
        name="password"
        type="password"
        label={t('common.password')}
        state={state}
        autoComplete="current-password"
        required
        aside={
          <Link href="/forgot-password" className="text-sm text-primary hover:underline">
            {t('auth.login.forgot')}
          </Link>
        }
      />

      <div className="flex items-center gap-2">
        <Checkbox id="remember" name="remember" />
        <Label htmlFor="remember" className="font-normal text-muted-foreground">
          {t('auth.login.remember')}
        </Label>
      </div>

      {captcha && <Captcha provider={captcha.provider} siteKey={captcha.site_key} />}

      <SubmitButton>{t('auth.login.submit')}</SubmitButton>

      {registrationEnabled && (
        <p className="text-center text-sm text-muted-foreground">
          {t('auth.login.noAccount')}{' '}
          <Link href="/register" className="font-medium text-primary hover:underline">
            {t('auth.login.register')}
          </Link>
        </p>
      )}
    </form>
  )
}
