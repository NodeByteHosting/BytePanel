import type { Metadata } from 'next'
import { redirect } from 'next/navigation'

import { getTranslations } from 'next-intl/server'

import { AuthHeading } from '@/packages/ui/components/auth/auth-heading'
import { providerName, SocialLogin } from '@/packages/ui/components/auth/social-login'
import { getCurrentUser, getPanelConfig, safeNext } from '@/packages/core/lib/server/auth'

import { LoginForm } from './login-form'

const OAUTH_ERRORS = ['account_not_registered', 'oauth_unverified', 'oauth_expired', 'oauth_failed'] as const

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('auth.login')
  return { title: t('submit') }
}

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string; expired?: string; reset?: string; oauth_error?: string; provider?: string }>
}) {
  const params = await searchParams
  const next = safeNext(params.next)

  if (await getCurrentUser()) redirect(next ?? '/dashboard')

  const [t, config] = await Promise.all([getTranslations('auth.login'), getPanelConfig()])

  const notice = params.reset ? t('passwordReset') : params.expired ? t('expired') : null

  const oauthError = OAUTH_ERRORS.find((code) => code === params.oauth_error)
  // Only name providers this panel offers; the query string is user-controlled
  const provider = config.oauth_providers.find((name) => name === params.provider)
  const error = oauthError ? t(`oauthErrors.${oauthError}`, { provider: provider ? providerName(provider) : t('providerFallback') }) : null

  return (
    <>
      <AuthHeading title={t('title')} subtitle={t('subtitle')} />
      <div className="grid gap-6">
        <LoginForm
          next={next}
          notice={notice}
          error={error}
          captcha={config.captcha}
          registrationEnabled={config.registration_enabled}
        />
        <SocialLogin providers={config.oauth_providers} next={next} />
      </div>
    </>
  )
}
