import type { Metadata } from 'next'
import Link from 'next/link'

import { getTranslations } from 'next-intl/server'

import { AuthHeading } from '@/packages/ui/components/auth/auth-heading'
import { Button } from '@/packages/ui/components/ui/button'
import { getPanelConfig } from '@/packages/core/lib/server/auth'

import { ResetPasswordForm } from './reset-password-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('auth.reset')
  return { title: t('title') }
}

export default async function ResetPasswordPage({
  searchParams,
}: {
  searchParams: Promise<{ token?: string; email?: string }>
}) {
  const { token, email } = await searchParams
  const [t, config] = await Promise.all([getTranslations('auth'), getPanelConfig()])

  if (!token || !email) {
    return (
      <>
        <AuthHeading title={t('reset.title')} subtitle={t('reset.invalidLink')} />
        <Button asChild className="h-11 w-full rounded-full">
          <Link href="/forgot-password">{t('forgot.submit')}</Link>
        </Button>
      </>
    )
  }

  return (
    <>
      <AuthHeading title={t('reset.title')} subtitle={t('reset.subtitle')} />
      <ResetPasswordForm token={token} email={email} captcha={config.captcha} />
    </>
  )
}
