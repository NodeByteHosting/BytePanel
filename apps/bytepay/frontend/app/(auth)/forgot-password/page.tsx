import type { Metadata } from 'next'

import { getTranslations } from 'next-intl/server'

import { AuthHeading } from '@/packages/ui/components/auth/auth-heading'
import { getPanelConfig } from '@/packages/core/lib/server/auth'

import { ForgotPasswordForm } from './forgot-password-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('auth.forgot')
  return { title: t('title') }
}

export default async function ForgotPasswordPage() {
  const [t, config] = await Promise.all([getTranslations('auth.forgot'), getPanelConfig()])

  return (
    <>
      <AuthHeading title={t('title')} subtitle={t('subtitle')} />
      <ForgotPasswordForm captcha={config.captcha} />
    </>
  )
}
