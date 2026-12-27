'use client'

import { useCallback, useEffect, useState, useTransition } from 'react'

import Link from 'next/link'
import { useRouter } from 'next/navigation'

import type { NotificationSummary } from '@/packages/core/types/api'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/packages/ui/components/ui/popover'
import { Bell, CheckCheck } from 'lucide-react'
import { useFormatter, useNow, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import {
  markAllNotificationsReadAction,
  markNotificationReadAction,
  notificationSummaryAction,
} from './actions'

const POLL_MS = 60_000

export function NotificationBell() {
  const t = useTranslations('notifications')
  const format = useFormatter()
  const now = useNow({ updateInterval: POLL_MS })
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [summary, setSummary] = useState<NotificationSummary | null>(null)
  const [, startTransition] = useTransition()

  const refresh = useCallback(async () => {
    const result = await notificationSummaryAction()
    if (result.ok) setSummary(result.data)
  }, [])

  useEffect(() => {
    let timer: ReturnType<typeof setInterval> | null = null
    const tick = () => {
      if (document.visibilityState === 'visible') void refresh()
    }
    const start = () => {
      tick()
      timer = setInterval(tick, POLL_MS)
    }
    const onVisible = () => document.visibilityState === 'visible' && tick()
    const onMessage = (event: MessageEvent) => {
      if (event.data?.type !== 'SHOW_NOTIFICATION') return
      const notification = event.data.notification as {
        title: string
        body?: string
        url?: string
      }
      toast(notification.title, {
        description: notification.body,
        action: notification.url
          ? {
              label: t('open'),
              onClick: () => router.push(notification.url as string),
            }
          : undefined,
      })
      void refresh()
    }

    const initial = setTimeout(start, 0)
    document.addEventListener('visibilitychange', onVisible)
    navigator.serviceWorker?.addEventListener('message', onMessage)
    return () => {
      clearTimeout(initial)
      if (timer) clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
      navigator.serviceWorker?.removeEventListener('message', onMessage)
    }
  }, [refresh, router, t])

  const openNotification = (id: number, url: string | null) => {
    setOpen(false)
    setSummary((current) =>
      current
        ? {
            unread: Math.max(
              0,
              current.unread -
                (current.latest.find((item) => item.id === id && !item.read)
                  ? 1
                  : 0)
            ),
            latest: current.latest.map((item) =>
              item.id === id ? { ...item, read: true } : item
            ),
          }
        : current
    )
    startTransition(async () => {
      await markNotificationReadAction(id)
    })
    if (!url) return
    if (/^https?:\/\//.test(url)) window.open(url, '_blank', 'noopener')
    else router.push(url)
  }

  const readAll = () =>
    startTransition(async () => {
      const result = await markAllNotificationsReadAction()
      if (!result.ok) return void toast.error(result.error)
      setSummary((current) =>
        current
          ? {
              unread: 0,
              latest: current.latest.map((item) => ({ ...item, read: true })),
            }
          : current
      )
    })

  const unread = summary?.unread ?? 0

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (next) void refresh()
      }}
    >
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="relative rounded-full"
          aria-label={unread ? t('bellUnread', { count: unread }) : t('bell')}
        >
          <Bell className="size-5" />
          {unread > 0 && (
            <span className="absolute right-1 top-1 flex min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-bold leading-4 text-primary-foreground tabular-nums">
              {unread > 9 ? '9+' : unread}
            </span>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        className="w-[min(22rem,calc(100vw-2rem))] p-0"
      >
        <div className="flex items-center justify-between gap-2 border-b border-border/60 px-4 py-3">
          <p className="text-sm font-semibold">{t('title')}</p>
          {unread > 0 && (
            <Button
              variant="ghost"
              size="sm"
              className="h-7 rounded-full text-xs"
              onClick={readAll}
            >
              <CheckCheck className="size-3.5" />
              {t('markAllRead')}
            </Button>
          )}
        </div>
        {!summary ? (
          <p className="px-4 py-8 text-center text-sm text-muted-foreground">
            {t('loading')}
          </p>
        ) : summary.latest.length === 0 ? (
          <div className="px-4 py-10 text-center">
            <Bell className="mx-auto size-6 text-muted-foreground/60" />
            <p className="mt-2 text-sm text-muted-foreground">{t('empty')}</p>
          </div>
        ) : (
          <ul className="max-h-[22rem] overflow-y-auto py-1">
            {summary.latest.map((notification) => (
              <li key={notification.id}>
                <button
                  type="button"
                  onClick={() =>
                    openNotification(notification.id, notification.url)
                  }
                  className="flex w-full gap-3 px-4 py-2.5 text-left transition-colors hover:bg-muted/60"
                >
                  <span
                    aria-hidden
                    className={cn(
                      'mt-1.5 size-2 shrink-0 rounded-full',
                      notification.read ? 'bg-transparent' : 'bg-primary'
                    )}
                  />
                  <span className="min-w-0 flex-1">
                    <span
                      className={cn(
                        'block text-sm',
                        !notification.read && 'font-semibold'
                      )}
                    >
                      {notification.title}
                    </span>
                    <span className="line-clamp-2 block text-xs text-muted-foreground">
                      {notification.body}
                    </span>
                    <span className="mt-0.5 block text-[11px] text-muted-foreground">
                      {format.relativeTime(
                        new Date(notification.created_at),
                        now
                      )}
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
        <div className="border-t border-border/60 p-2">
          <Button
            asChild
            variant="ghost"
            size="sm"
            className="w-full rounded-lg"
          >
            <Link href="/notifications" onClick={() => setOpen(false)}>
              {t('viewAll')}
            </Link>
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  )
}
