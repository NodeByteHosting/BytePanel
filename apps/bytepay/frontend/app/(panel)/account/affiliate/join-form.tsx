'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { joinAffiliateAction } from './actions'

export function JoinAffiliateForm({ custom }: { custom: boolean }) {
  const t = useTranslations('account.affiliate')
  const router = useRouter()
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pending, start] = useTransition()

  return (
    <form
      className="grid gap-4 sm:max-w-md"
      onSubmit={(event) => {
        event.preventDefault()
        start(async () => {
          const result = await joinAffiliateAction(custom ? code : null)
          if (!result.ok) {
            setError(result.error)
            return
          }
          toast.success(t('joined'))
          router.refresh()
        })
      }}
    >
      {custom && (
        <div className="grid gap-2">
          <Label htmlFor="affiliate-code">{t('chooseCode')}</Label>
          <Input
            id="affiliate-code"
            value={code}
            onChange={(event) => {
              setCode(event.target.value.replace(/[^A-Za-z0-9]/g, ''))
              setError(null)
            }}
            minLength={5}
            maxLength={25}
            required
            className="h-11 font-mono"
            aria-invalid={error ? true : undefined}
          />
          <p className="text-xs text-muted-foreground">{t('codeHint')}</p>
        </div>
      )}
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Button
        type="submit"
        className="h-11 rounded-full sm:w-auto sm:justify-self-start sm:px-8"
        disabled={pending}
      >
        {pending && <Spinner />}
        {t('join')}
      </Button>
    </form>
  )
}
