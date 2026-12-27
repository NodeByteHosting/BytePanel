import Link from 'next/link'

import { SearchX } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { Button } from '@/packages/ui/components/ui/button'

export default async function NotFound() {
  const t = await getTranslations()

  return (
    <div className="flex min-h-[60svh] flex-col items-center justify-center gap-4 px-4 text-center">
      <span className="flex size-14 items-center justify-center rounded-2xl bg-primary/10 text-primary">
        <SearchX className="size-7" />
      </span>
      <h1 className="text-2xl font-bold">{t('errors.notFound')}</h1>
      <Button asChild className="rounded-full">
        <Link href="/dashboard">{t('nav.dashboard')}</Link>
      </Button>
    </div>
  )
}
