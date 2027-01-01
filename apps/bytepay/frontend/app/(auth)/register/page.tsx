import type { Metadata } from 'next'
import { redirect } from 'next/navigation'

import { getTranslations } from 'next-intl/server'

import { AuthHeading } from '@/packages/ui/components/auth/auth-heading'
import { getCurrentUser, getPanelConfig, safeNext } from '@/packages/core/lib/server/auth'

import { RegisterForm } from './register-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('auth.register')
  return { title: t('title') }
}

export default async function RegisterPage({ searchParams }: { searchParams: Promise<{ next?: string }> }) {
  const next = safeNext((await searchParams).next)
  if (await getCurrentUser()) redirect(next ?? '/dashboard')

  const config = await getPanelConfig()
  if (!config.registration_enabled) redirect('/login')

  const t = await getTranslations('auth.register')

  return (
    <>
      <AuthHeading title={t('title')} subtitle={t('subtitle')} />
      <RegisterForm captcha={config.captcha} tosUrl={config.tos_url} properties={config.registration_properties} next={next} />
    </>
  )
}
