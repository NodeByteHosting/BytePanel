'use client'

import { useState, useTransition } from 'react'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { useTranslations } from 'next-intl'

import { decideAuthorizationAction } from './actions'

export function ConsentForm({ query }: { query: Record<string, string> }) {
  const t = useTranslations('oauthConsent')
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState<'approve' | 'deny' | null>(null)
  const [, start] = useTransition()

  const decide = (decision: 'approve' | 'deny') =>
    start(async () => {
      setPending(decision)
      const result = await decideAuthorizationAction(decision, query)
      setPending(null)
      if (result?.error) setError(result.error)
    })

  return (
    <div className="grid gap-3">
      {error && <p className="text-sm text-destructive">{error}</p>}
      <div className="grid gap-2 sm:grid-cols-2">
        <Button
          variant="outline"
          className="h-11 rounded-full"
          disabled={pending !== null}
          onClick={() => decide('deny')}
        >
          {pending === 'deny' && <Spinner />}
          {t('deny')}
        </Button>
        <Button
          className="h-11 rounded-full"
          disabled={pending !== null}
          onClick={() => decide('approve')}
        >
          {pending === 'approve' && <Spinner />}
          {t('allow')}
        </Button>
      </div>
    </div>
  )
}
