import type { Metadata } from 'next'
import Link from 'next/link'

import {
  listNotifications,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { Bell, Settings2 } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { NotificationList } from './notification-list'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('notifications')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ page?: string; filter?: string }> }

export default async function NotificationsPage({ searchParams }: Props) {
  const query = await searchParams
  const unreadOnly = query.filter === 'unread'
  const [notifications, t] = await Promise.all([
    listNotifications(parseId(query.page) ?? 1, unreadOnly),
    getTranslations('notifications'),
  ])

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <PageHeader
        title={t('title')}
        description={t('subtitle', { count: notifications.meta.unread })}
        actions={
          <Button asChild variant="outline" className="rounded-full">
            <Link href="/account/notifications">
              <Settings2 className="size-4" />
              {t('settings')}
            </Link>
          </Button>
        }
      />
      <div className="flex gap-1">
        {[
          { key: 'all', href: '/notifications', active: !unreadOnly },
          {
            key: 'unread',
            href: '/notifications?filter=unread',
            active: unreadOnly,
          },
        ].map((tab) => (
          <Link
            key={tab.key}
            href={tab.href}
            className={cn(
              'rounded-full px-3.5 py-1.5 text-sm font-medium transition-colors',
              tab.active
                ? 'bg-primary/10 text-primary'
                : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
            )}
          >
            {t(`filters.${tab.key}`)}
          </Link>
        ))}
      </div>
      {notifications.data.length === 0 ? (
        <EmptyState
          icon={Bell}
          title={unreadOnly ? t('emptyUnread') : t('empty')}
        />
      ) : (
        <NotificationList
          notifications={notifications.data}
          unread={notifications.meta.unread}
        />
      )}
      <ListPagination
        meta={notifications.meta}
        path="/notifications"
        params={{ filter: unreadOnly ? 'unread' : undefined }}
      />
    </div>
  )
}
