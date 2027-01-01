import type { Metadata } from 'next'

import { requireUser } from '@/packages/core/lib/server/auth'
import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type { ApiResponse } from '@/packages/core/types/api'
import { Check, ShieldCheck, TriangleAlert } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { ConsentForm } from './consent-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('oauthConsent')
  return { title: t('title') }
}

const PARAMS = [
  'response_type',
  'client_id',
  'redirect_uri',
  'scope',
  'state',
  'code_challenge',
  'code_challenge_method',
  'prompt',
]

type Inspection = {
  client: { id: string; name: string }
  redirect_host: string | null
  scopes: { id: string; description: string }[]
}

type Props = { searchParams: Promise<Record<string, string | string[]>> }

export default async function AuthorizePage({ searchParams }: Props) {
  const user = await requireUser()
  const raw = await searchParams
  const query = Object.fromEntries(
    PARAMS.flatMap((key) => {
      const value = raw[key]
      return typeof value === 'string' ? [[key, value]] : []
    })
  )
  const t = await getTranslations('oauthConsent')

  let inspection: Inspection | null = null
  let problem: string | null = null
  try {
    inspection = (
      await backend<ApiResponse<Inspection>>('oauth/authorize/inspect', {
        method: 'POST',
        body: { query },
      })
    ).data
  } catch (error) {
    problem =
      error instanceof BackendError && error.code !== 'unavailable'
        ? error.message
        : t('unavailable')
  }

  return (
    <div className="mx-auto grid w-full max-w-md gap-6">
      {inspection ? (
        <>
          <div className="grid justify-items-center gap-3 text-center">
            <span className="flex size-14 items-center justify-center rounded-2xl bg-primary/10 text-primary">
              <ShieldCheck className="size-7" />
            </span>
            <h1 className="text-2xl font-bold tracking-tight">
              {t('heading', { app: inspection.client.name })}
            </h1>
            <p className="text-sm text-muted-foreground">
              {t('signedInAs', { email: user.email })}
            </p>
          </div>
          <section className="grid gap-3 rounded-2xl border border-border/60 bg-card/60 p-5">
            <p className="text-sm font-medium">{t('wants')}</p>
            <ul className="grid gap-2">
              {(inspection.scopes.length
                ? inspection.scopes
                : [{ id: 'basic', description: t('basic') }]
              ).map((scope) => (
                <li key={scope.id} className="flex items-start gap-2 text-sm">
                  <Check className="mt-0.5 size-4 shrink-0 text-emerald-500" />
                  {scope.description}
                </li>
              ))}
            </ul>
            {inspection.redirect_host && (
              <p className="text-xs text-muted-foreground">
                {t('redirectNote', { host: inspection.redirect_host })}
              </p>
            )}
          </section>
          <ConsentForm query={query} />
        </>
      ) : (
        <div className="grid justify-items-center gap-3 text-center">
          <span className="flex size-14 items-center justify-center rounded-2xl bg-destructive/10 text-destructive">
            <TriangleAlert className="size-7" />
          </span>
          <h1 className="text-xl font-bold">{t('invalidTitle')}</h1>
          <p className="text-sm text-muted-foreground">{problem}</p>
        </div>
      )}
    </div>
  )
}
