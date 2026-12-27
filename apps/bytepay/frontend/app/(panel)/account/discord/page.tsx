import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import { getDiscordLink } from '@/packages/core/lib/server/client-area'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Button } from '@/packages/ui/components/ui/button'
import { CheckCircle2, Link2, TriangleAlert } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { UnlinkDiscordButton } from './unlink-button'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('account.discord')
  return { title: t('title') }
}

type Props = {
  searchParams: Promise<{ state?: string; error?: string; linked?: string }>
}

const ERRORS = ['cancelled', 'expired', 'wrong_account', 'taken', 'failed']

export default async function DiscordPage({ searchParams }: Props) {
  const [status, query, t, format] = await Promise.all([
    getDiscordLink(),
    searchParams,
    getTranslations('account.discord'),
    getFormatter(),
  ])
  if (!status.enabled) notFound()

  const error = query.error && ERRORS.includes(query.error) ? query.error : null
  const start = `/account/discord/start${query.state ? `?state=${encodeURIComponent(query.state)}` : ''}`

  return (
    <SectionCard title={t('title')} description={t('description')}>
      <div className="space-y-5">
        {query.linked && status.linked && (
          <p className="flex items-center gap-2 rounded-lg bg-emerald-500/10 px-3 py-2 text-sm text-emerald-600 dark:text-emerald-400">
            <CheckCircle2 className="size-4" />
            {t('linkedNow')}
          </p>
        )}
        {error && (
          <p className="flex items-center gap-2 rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive">
            <TriangleAlert className="size-4" />
            {t(`errors.${error}`)}
          </p>
        )}

        {status.linked ? (
          <div className="flex flex-col gap-4 rounded-xl border border-border/60 bg-card/60 p-4 sm:flex-row sm:items-center">
            {status.linked.avatar_url ? (
              <img
                src={status.linked.avatar_url}
                alt=""
                className="size-12 rounded-full"
              />
            ) : (
              <span className="flex size-12 items-center justify-center rounded-full bg-[#5865F2] text-lg font-bold text-white">
                {status.linked.username.slice(0, 1).toUpperCase()}
              </span>
            )}
            <div className="min-w-0 flex-1">
              <p className="font-medium">{status.linked.username}</p>
              <p className="text-xs text-muted-foreground">
                {t('linkedSince', {
                  date: format.dateTime(new Date(status.linked.linked_at), {
                    dateStyle: 'medium',
                  }),
                })}
              </p>
            </div>
            <UnlinkDiscordButton />
          </div>
        ) : (
          <div className="space-y-4">
            {query.state && (
              <p className="rounded-lg border border-[#5865F2]/40 bg-[#5865F2]/10 px-3 py-2 text-sm">
                {t('fromBot')}
              </p>
            )}
            <ul className="space-y-1.5 text-sm text-muted-foreground">
              {(['perk1', 'perk2', 'perk3'] as const).map((perk) => (
                <li key={perk} className="flex gap-2">
                  <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-[#5865F2]" />
                  {t(perk)}
                </li>
              ))}
            </ul>
            <Button
              asChild
              className="rounded-full bg-[#5865F2] text-white hover:bg-[#4752C4]"
            >
              <a href={start}>
                <Link2 className="size-4" />
                {t('link')}
              </a>
            </Button>
          </div>
        )}
      </div>
    </SectionCard>
  )
}
