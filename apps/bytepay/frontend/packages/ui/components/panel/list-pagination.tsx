import Link from 'next/link'

import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { Button } from '@/packages/ui/components/ui/button'
import type { Paginated } from '@/packages/core/types/api'

interface ListPaginationProps {
  meta: Paginated<unknown>['meta']
  path: string
  /** Other query params to keep when changing page (e.g. the status filter). */
  params?: Record<string, string | undefined>
}

export function ListPagination({ meta, path, params = {} }: ListPaginationProps) {
  const t = useTranslations('common')
  if (meta.last_page <= 1) return null

  const href = (page: number) => {
    const query = new URLSearchParams()
    for (const [key, value] of Object.entries(params)) if (value) query.set(key, value)
    if (page > 1) query.set('page', String(page))
    const qs = query.toString()
    return qs ? `${path}?${qs}` : path
  }

  const hasPrevious = meta.current_page > 1
  const hasNext = meta.current_page < meta.last_page

  return (
    <div className="flex items-center justify-between gap-4 pt-2">
      <p className="text-sm text-muted-foreground">{t('pageOf', { page: meta.current_page, total: meta.last_page })}</p>
      <div className="flex gap-2">
        <Button variant="outline" size="sm" asChild={hasPrevious} disabled={!hasPrevious}>
          {hasPrevious ? (
            <Link href={href(meta.current_page - 1)}>
              <ChevronLeft />
              {t('previous')}
            </Link>
          ) : (
            <span>
              <ChevronLeft />
              {t('previous')}
            </span>
          )}
        </Button>
        <Button variant="outline" size="sm" asChild={hasNext} disabled={!hasNext}>
          {hasNext ? (
            <Link href={href(meta.current_page + 1)}>
              {t('next')}
              <ChevronRight />
            </Link>
          ) : (
            <span>
              {t('next')}
              <ChevronRight />
            </span>
          )}
        </Button>
      </div>
    </div>
  )
}
