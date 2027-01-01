'use client'

import { useEffect } from 'react'

import { Button } from '@/packages/ui/components/ui/button'
import { RefreshCw, TriangleAlert } from 'lucide-react'
import { useTranslations } from 'next-intl'

export default function PanelError({
  error,
  reset,
}: {
  error: Error & { digest?: string }
  reset: () => void
}) {
  const t = useTranslations()

  useEffect(() => {
    console.error(error)
  }, [error])

  return (
    <div className="flex min-h-[50svh] flex-col items-center justify-center gap-4 text-center">
      <span className="flex size-14 items-center justify-center rounded-2xl bg-destructive/10 text-destructive">
        <TriangleAlert className="size-7" />
      </span>
      <p className="max-w-md text-muted-foreground">
        {t('errors.unavailable')}
      </p>
      <Button onClick={reset} variant="outline" className="rounded-full">
        <RefreshCw />
        {t('errors.retry')}
      </Button>
    </div>
  )
}
