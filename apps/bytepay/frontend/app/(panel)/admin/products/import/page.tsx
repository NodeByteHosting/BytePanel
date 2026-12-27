import type { Metadata } from 'next'
import Link from 'next/link'

import {
  getAdminDedicatedImport,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { RefreshCw, TriangleAlert } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { ImportTable } from './import-table'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.dedicatedImport')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ refresh?: string }> }

export default async function DedicatedImportPage({ searchParams }: Props) {
  await requireAdmin('admin.products.create')
  const refresh = (await searchParams).refresh === '1'
  const [data, t, tProducts] = await Promise.all([
    getAdminDedicatedImport(refresh),
    getTranslations('admin.dedicatedImport'),
    getTranslations('admin.products'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/products', label: tProducts('title') }}
        title={t('title')}
        description={t('subtitle')}
        actions={
          data.configured && (
            <Button asChild variant="outline" className="rounded-full">
              <Link href="/admin/products/import?refresh=1">
                <RefreshCw className="size-4" />
                {t('refresh')}
              </Link>
            </Button>
          )
        }
      />
      {!data.configured ? (
        <p className="rounded-xl border border-dashed border-border/80 px-6 py-10 text-center text-sm text-muted-foreground">
          {t('notConfigured')}{' '}
          <Link href="/admin/servers" className="text-primary hover:underline">
            {t('openServers')}
          </Link>
        </p>
      ) : (
        <>
          {data.error && (
            <p className="flex items-start gap-2 rounded-xl border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm">
              <TriangleAlert className="mt-0.5 size-4 shrink-0 text-destructive" />
              {t('fetchFailed', { message: data.error })}
            </p>
          )}
          <ImportTable data={data} />
        </>
      )}
    </>
  )
}
