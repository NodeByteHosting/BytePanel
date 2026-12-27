import type { Metadata } from 'next'
import Link from 'next/link'
import { redirect } from 'next/navigation'

import { CheckCircle2, XCircle } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { AuthHeading } from '@/packages/ui/components/auth/auth-heading'
import { Button } from '@/packages/ui/components/ui/button'
import { getCurrentUser, getPanelConfig } from '@/packages/core/lib/server/auth'
import { backend } from '@/packages/core/lib/server/backend'

import { ResendVerificationForm } from './resend-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('auth.verify')
  return { title: t('title') }
}

type Params = { id?: string; hash?: string; expires?: string; signature?: string }

async function verify({ id, hash, expires, signature }: Required<Params>): Promise<boolean> {
  try {
    await backend(`auth/email/verify/${encodeURIComponent(id)}/${encodeURIComponent(hash)}`, {
      method: 'POST',
      token: false,
      query: { expires, signature },
    })
    return true
  } catch {
    return false
  }
}

export default async function VerifyEmailPage({ searchParams }: { searchParams: Promise<Params> }) {
  const params = await searchParams
  const t = await getTranslations('auth.verify')

  if (params.id && params.hash && params.expires && params.signature) {
    const ok = await verify(params as Required<Params>)
    return (
      <div className="space-y-6 text-center">
        {ok ? (
          <CheckCircle2 className="mx-auto size-14 text-primary" />
        ) : (
          <XCircle className="mx-auto size-14 text-destructive" />
        )}
        <h1 className="text-2xl font-bold tracking-tight">{ok ? t('success') : t('failed')}</h1>
        <Button asChild className="h-11 w-full rounded-full">
          <Link href="/dashboard">{t('continue')}</Link>
        </Button>
      </div>
    )
  }

  const user = await getCurrentUser()
  if (!user) redirect('/login?next=/verify-email')
  if (user.email_verified) redirect('/dashboard')

  const config = await getPanelConfig()

  return (
    <>
      <AuthHeading title={t('title')} subtitle={t('subtitle', { email: user.email })} />
      <ResendVerificationForm captcha={config.captcha} />
    </>
  )
}
