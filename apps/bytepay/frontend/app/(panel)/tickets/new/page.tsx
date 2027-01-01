import type { Metadata } from 'next'
import Link from 'next/link'

import { HELP_CENTER_URL } from '@/packages/core/constants/links'
import { getPanelConfig } from '@/packages/core/lib/server/auth'
import {
  getTicketOptions,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Input } from '@/packages/ui/components/ui/input'
import { BookOpen, Search } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { NewTicketForm } from './new-ticket-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('tickets')
  return { title: t('new') }
}

export default async function NewTicketPage({
  searchParams,
}: {
  searchParams: Promise<{ service?: string }>
}) {
  const [options, t, tHelp, config, { service }] = await Promise.all([
    getTicketOptions(),
    getTranslations('tickets'),
    getTranslations('help'),
    getPanelConfig().catch(() => null),
    searchParams,
  ])

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <PageHeader
        back={{ href: '/tickets', label: t('title') }}
        title={t('new')}
        description={t('newSubtitle')}
      />
      {config && !config.features?.knowledgebase && (
        <div className="space-y-2 rounded-xl border border-border/60 bg-card/60 p-4">
          <p className="flex items-center gap-2 text-sm font-medium">
            <BookOpen className="size-4 text-primary" />
            {tHelp('beforeTicket')}
          </p>
          <a
            href={HELP_CENTER_URL}
            target="_blank"
            rel="noopener"
            className="text-xs text-primary hover:underline"
          >
            {tHelp('browseAll')}
          </a>
        </div>
      )}
      {config?.features?.knowledgebase && (
        <div className="space-y-3 rounded-xl border border-border/60 bg-card/60 p-4">
          <p className="flex items-center gap-2 text-sm font-medium">
            <BookOpen className="size-4 text-primary" />
            {tHelp('beforeTicket')}
          </p>
          <form action="/help" method="get" className="relative">
            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              name="search"
              placeholder={tHelp('searchPlaceholder')}
              aria-label={tHelp('searchPlaceholder')}
              className="h-10 pl-9"
            />
          </form>
          <Link href="/help" className="text-xs text-primary hover:underline">
            {tHelp('browseAll')}
          </Link>
        </div>
      )}
      <NewTicketForm options={options} serviceId={parseId(service)} />
    </div>
  )
}
