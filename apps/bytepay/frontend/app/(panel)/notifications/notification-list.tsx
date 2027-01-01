'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type { AppNotification } from '@/packages/core/types/api'
import { Button } from '@/packages/ui/components/ui/button'
import { ArrowUpRight, CheckCheck } from 'lucide-react'
import { useFormatter, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import {
  markAllNotificationsReadAction,
  markNotificationReadAction,
} from './actions'

export function NotificationList({
  notifications,
  unread,
}: {
  notifications: AppNotification[]
  unread: number
}) {
  const t = useTranslations('notifications')
  const format = useFormatter()
  const router = useRouter()
  const [pending, start] = useTransition()

  const open = (notification: AppNotification) =>
    start(async () => {
      if (!notification.read) await markNotificationReadAction(notification.id)
      if (!notification.url) return router.refresh()
      if (/^https?:\/\//.test(notification.url))
        window.open(notification.url, '_blank', 'noopener')
      else router.push(notification.url)
    })

  return (
    <div className="space-y-3">
      {unread > 0 && (
        <div className="flex justify-end">
          <Button
            variant="ghost"
            size="sm"
            className="rounded-full"
            disabled={pending}
            onClick={() =>
              start(async () => {
                const result = await markAllNotificationsReadAction()
                if (!result.ok) return void toast.error(result.error)
                router.refresh()
              })
            }
          >
            <CheckCheck className="size-4" />
            {t('markAllRead')}
          </Button>
        </div>
      )}
      <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
        {notifications.map((notification) => (
          <li key={notification.id}>
            <button
              type="button"
              onClick={() => open(notification)}
              disabled={pending}
              className={cn(
                'flex w-full items-start gap-3 px-4 py-3.5 text-left transition-colors hover:bg-muted/40',
                !notification.read && 'bg-primary/[0.03]'
              )}
            >
              <span
                aria-hidden
                className={cn(
                  'mt-1.5 size-2 shrink-0 rounded-full',
                  notification.read ? 'bg-border' : 'bg-primary'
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
                <span className="mt-0.5 block text-sm text-muted-foreground">
                  {notification.body}
                </span>
                <span className="mt-1 block text-xs text-muted-foreground">
                  {format.dateTime(new Date(notification.created_at), {
                    dateStyle: 'medium',
                    timeStyle: 'short',
                  })}
                </span>
              </span>
              {notification.url && (
                <ArrowUpRight className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
              )}
            </button>
          </li>
        ))}
      </ul>
    </div>
  )
}
