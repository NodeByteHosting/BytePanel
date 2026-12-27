'use client'

import { useTransition } from 'react'

import type { SessionInfo } from '@/packages/core/types/api'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Monitor, Smartphone } from 'lucide-react'
import { useFormatter, useNow, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { revokeOtherSessionsAction, revokeSessionAction } from './actions'

export function SessionsList({ sessions }: { sessions: SessionInfo[] }) {
  const t = useTranslations('security.sessions')
  const format = useFormatter()
  const now = useNow({ updateInterval: 60_000 })
  const [pending, startTransition] = useTransition()
  const others = sessions.filter((session) => !session.current).length

  const run = (task: () => Promise<void>, message: string) =>
    startTransition(async () => {
      try {
        await task()
        toast.success(message)
      } catch {
        toast.error(t('error'))
      }
    })

  return (
    <SectionCard
      title={t('title')}
      description={t('description')}
      action={
        others > 0 && (
          <Button
            variant="outline"
            className="rounded-full"
            disabled={pending}
            onClick={() => run(revokeOtherSessionsAction, t('revokedOthers'))}
          >
            {pending && <Spinner />}
            {t('revokeOthers')}
          </Button>
        )
      }
    >
      <ul className="divide-y divide-border/60">
        {sessions.map((session) => {
          const Icon = session.is_mobile ? Smartphone : Monitor
          return (
            <li
              key={session.id}
              className="flex items-center gap-4 py-3 first:pt-0 last:pb-0"
            >
              <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted/60 text-muted-foreground">
                <Icon className="size-5" />
              </span>
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-2 font-medium">
                  {session.device}
                  {session.current && (
                    <span className="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">
                      {t('current')}
                    </span>
                  )}
                </p>
                <p className="truncate text-sm text-muted-foreground">
                  {[
                    session.ip_address,
                    format.relativeTime(new Date(session.last_activity), now),
                    session.panel ? t('panel') : t('classic'),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
              {!session.current && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={pending}
                  onClick={() =>
                    run(() => revokeSessionAction(session.id), t('revoked'))
                  }
                >
                  {t('revoke')}
                </Button>
              )}
            </li>
          )
        })}
      </ul>
    </SectionCard>
  )
}
