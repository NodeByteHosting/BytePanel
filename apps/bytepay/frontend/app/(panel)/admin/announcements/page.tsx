import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminAnnouncements,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import {
  AdminRow,
  AdminTable,
  Cell,
  CellLink,
  EmptyRow,
} from '@/packages/ui/components/admin/admin-table'
import { SearchBar } from '@/packages/ui/components/admin/search-bar'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import {
  ContentStatusBadge,
  contentStatus,
} from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import { Plus } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.announcements')
  return { title: t('title') }
}

const STATUSES = ['published', 'scheduled', 'draft'] as const

type Props = {
  searchParams: Promise<{ search?: string; page?: string; status?: string }>
}

export default async function AnnouncementsAdminPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.announcements.view')
  const query = await searchParams
  const status = STATUSES.find((entry) => entry === query.status)
  const [announcements, t, tContent, tCommon, format] = await Promise.all([
    listAdminAnnouncements({
      search: query.search,
      status,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.announcements'),
    getTranslations('admin.content'),
    getTranslations('admin.common'),
    getFormatter(),
  ])

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.announcements.create') && (
            <Button asChild className="rounded-full">
              <Link href="/admin/announcements/new">
                <Plus className="size-4" />
                {t('new')}
              </Link>
            </Button>
          )
        }
      />
      <SearchBar
        path="/admin/announcements"
        value={query.search}
        keep={{ status }}
        placeholder={t('searchPlaceholder')}
      />
      <FilterTabs
        path="/admin/announcements"
        param="status"
        current={status}
        options={[
          { value: undefined, label: tCommon('all') },
          ...STATUSES.map((entry) => ({
            value: entry,
            label: tContent(`status.${entry}`),
          })),
        ]}
      />
      <AdminTable head={[t('announcement'), tContent('publishAt')]}>
        {announcements.data.length === 0 ? (
          <EmptyRow colSpan={2}>
            {query.search || status ? tCommon('noResults') : t('empty')}
          </EmptyRow>
        ) : (
          announcements.data.map((announcement) => (
            <AdminRow key={announcement.id}>
              <CellLink
                href={`/admin/announcements/${announcement.id}`}
                sub={
                  <span className="flex min-w-0 items-center gap-2">
                    <ContentStatusBadge
                      status={contentStatus(
                        announcement.is_active,
                        announcement.published_at
                      )}
                    />
                    <span className="truncate">{announcement.description}</span>
                  </span>
                }
              >
                {announcement.title}
              </CellLink>
              <Cell className="whitespace-nowrap text-muted-foreground">
                {announcement.published_at
                  ? format.dateTime(new Date(announcement.published_at), {
                      dateStyle: 'medium',
                      timeStyle: 'short',
                    })
                  : tCommon('none')}
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={announcements.meta}
        path="/admin/announcements"
        params={{ search: query.search, status }}
      />
    </>
  )
}
