import type { Metadata } from 'next'
import { redirect } from 'next/navigation'

import { getTranslations } from 'next-intl/server'

import { AuthHeading } from '@/packages/ui/components/auth/auth-heading'
import { getTwoFactorChallenge } from '@/packages/core/lib/server/session'

import { TwoFactorForm } from './two-factor-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('auth.twoFactor')
  return { title: t('title') }
}

export default async function TwoFactorPage() {
  if (!(await getTwoFactorChallenge())) redirect('/login')

  const t = await getTranslations('auth.twoFactor')

  return (
    <>
      <AuthHeading title={t('title')} subtitle={t('subtitle')} />
      <TwoFactorForm />
    </>
  )
}
