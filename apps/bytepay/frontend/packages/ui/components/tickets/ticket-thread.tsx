'use client'

import { useState } from 'react'

import type { TicketMessage } from '@/packages/core/types/api'
import { Logo } from '@/packages/ui/components/logo'
import {
  Avatar,
  AvatarFallback,
  AvatarImage,
} from '@/packages/ui/components/ui/avatar'
import { ChevronsUpDown, Download, FileText } from 'lucide-react'
import { useFormatter, useNow, useTranslations } from 'next-intl'

import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

type ThreadMessage = Omit<TicketMessage, 'created_at'> & {
  created_at: string | null
}

interface TicketThreadProps {
  messages: ThreadMessage[]
  /** Whose replies sit on the right: the customer's in the client area, staff's in admin. */
  viewer: 'customer' | 'staff'
  /** Attachment download path prefix, e.g. /tickets/12/attachments */
  attachmentBase: string
}

const COLLAPSE_OVER = 6
const KEEP_FIRST = 1
const KEEP_LAST = 4
const GROUP_WITHIN_MS = 30 * 60 * 1000

export function TicketThread({
  messages,
  viewer,
  attachmentBase,
}: TicketThreadProps) {
  const t = useTranslations('tickets')
  const format = useFormatter()
  const now = useNow({ updateInterval: 60_000 })
  const [expanded, setExpanded] = useState(false)

  const hidden =
    !expanded && messages.length > COLLAPSE_OVER
      ? messages.length - KEEP_FIRST - KEEP_LAST
      : 0
  const visible =
    hidden > 0
      ? [...messages.slice(0, KEEP_FIRST), null, ...messages.slice(-KEEP_LAST)]
      : messages

  return (
    <ol className="space-y-1">
      {visible.map((message, index) => {
        if (!message) {
          return (
            <li key="collapsed" className="py-3">
              <button
                type="button"
                onClick={() => setExpanded(true)}
                className="flex w-full items-center gap-3 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
              >
                <span className="h-px flex-1 bg-border" />
                <span className="inline-flex items-center gap-1.5 rounded-full border border-border/60 bg-card px-3 py-1">
                  <ChevronsUpDown className="size-3.5" />
                  {t('thread.showEarlier', { count: hidden })}
                </span>
                <span className="h-px flex-1 bg-border" />
              </button>
            </li>
          )
        }

        const previous = visible[index - 1]
        const grouped =
          !!previous &&
          previous.staff === message.staff &&
          previous.author === message.author &&
          !!previous.created_at &&
          !!message.created_at &&
          new Date(message.created_at).getTime() -
            new Date(previous.created_at).getTime() <
            GROUP_WITHIN_MS
        const mine = viewer === 'staff' ? message.staff : !message.staff
        const date = message.created_at ? new Date(message.created_at) : null

        return (
          <li
            key={message.id}
            className={cn(
              'flex gap-3',
              mine && 'flex-row-reverse',
              !grouped && 'pt-4 first:pt-0'
            )}
          >
            <div className="w-8 shrink-0">
              {!grouped &&
                (message.staff ? (
                  <span className="flex size-8 items-center justify-center rounded-full border border-border/60 bg-background">
                    <Logo size={20} />
                  </span>
                ) : (
                  <Avatar className="size-8">
                    {message.author_avatar && (
                      <AvatarImage src={message.author_avatar} alt="" />
                    )}
                    <AvatarFallback className="bg-muted text-xs">
                      {(message.author ?? '?').slice(0, 1).toUpperCase()}
                    </AvatarFallback>
                  </Avatar>
                ))}
            </div>

            <div
              className={cn(
                'flex min-w-0 max-w-[85%] flex-col gap-1',
                mine && 'items-end'
              )}
            >
              {!grouped && (
                <p
                  className={cn(
                    'flex items-baseline gap-2 px-1 text-xs',
                    mine && 'flex-row-reverse'
                  )}
                >
                  <span className="font-semibold text-foreground">
                    {message.author}
                  </span>
                  {message.staff && (
                    <span className="rounded-full bg-primary/15 px-1.5 py-px text-[10px] font-semibold uppercase tracking-wide text-primary">
                      {t('staff')}
                    </span>
                  )}
                  {date && (
                    <time
                      dateTime={message.created_at!}
                      title={format.dateTime(date, {
                        dateStyle: 'medium',
                        timeStyle: 'short',
                      })}
                      className="text-muted-foreground"
                    >
                      {format.relativeTime(date, now)}
                    </time>
                  )}
                </p>
              )}

              <div
                className={cn(
                  'rounded-2xl border px-4 py-2.5',
                  message.staff
                    ? 'border-primary/25 bg-primary/10'
                    : 'border-border/60 bg-card/70',
                  mine ? 'rounded-tr-md' : 'rounded-tl-md'
                )}
              >
                <div
                  className="prose prose-sm max-w-none break-words dark:prose-invert prose-p:my-1.5 prose-a:text-primary first:prose-p:mt-0 last:prose-p:mb-0"
                  dangerouslySetInnerHTML={{ __html: message.html }}
                />
                {message.attachments.length > 0 && (
                  <ul className="mt-3 flex flex-wrap gap-2">
                    {message.attachments.map((attachment) => (
                      <li key={attachment.id}>
                        <a
                          href={`${attachmentBase}/${attachment.id}`}
                          className="flex max-w-full items-center gap-2 rounded-lg border border-border/70 bg-background/60 px-3 py-1.5 text-xs transition-colors hover:border-primary/40"
                        >
                          <FileText className="size-4 shrink-0 text-muted-foreground" />
                          <span className="max-w-48 truncate font-medium">
                            {attachment.filename}
                          </span>
                          <span className="shrink-0 text-muted-foreground">
                            {formatBytes(attachment.size)}
                          </span>
                          <Download className="size-3.5 shrink-0 text-muted-foreground" />
                        </a>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </div>
          </li>
        )
      })}
    </ol>
  )
}
