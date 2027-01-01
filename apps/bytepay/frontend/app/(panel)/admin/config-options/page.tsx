import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminConfigOptions,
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
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { EyeOff, Plus } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.configOptions')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ search?: string; page?: string }> }

export default async function ConfigOptionsPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.config_options.viewAny')
  const query = await searchParams
  const [optionsList, t, tCommon] = await Promise.all([
    listAdminConfigOptions({
      search: query.search,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.configOptions'),
    getTranslations('admin.common'),
  ])

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.config_options.create') && (
            <Button asChild className="rounded-full">
              <Link href="/admin/config-options/new">
                <Plus className="size-4" />
                {t('new')}
              </Link>
            </Button>
          )
        }
      />
      <SearchBar
        path="/admin/config-options"
        value={query.search}
        placeholder={t('searchPlaceholder')}
      />
      <AdminTable head={[t('name'), t('type'), t('choices'), t('products')]}>
        {optionsList.data.length === 0 ? (
          <EmptyRow colSpan={4}>
            {query.search ? tCommon('noResults') : t('empty')}
          </EmptyRow>
        ) : (
          optionsList.data.map((option) => (
            <AdminRow
              key={option.id}
              className={option.hidden ? 'opacity-60' : undefined}
            >
              <CellLink
                href={`/admin/config-options/${option.id}`}
                sub={option.env_variable ?? undefined}
              >
                <span className="inline-flex items-center gap-1.5">
                  {option.hidden && (
                    <EyeOff className="size-3.5 text-muted-foreground" />
                  )}
                  {option.name}
                </span>
              </CellLink>
              <Cell>{t(`types.${option.type}`)}</Cell>
              <Cell className="tabular-nums">
                {option.children_count || '—'}
              </Cell>
              <Cell className="tabular-nums">{option.products_count}</Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={optionsList.meta}
        path="/admin/config-options"
        params={{ search: query.search }}
      />
    </>
  )
}
