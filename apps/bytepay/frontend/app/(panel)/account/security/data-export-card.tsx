import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Button } from '@/packages/ui/components/ui/button'
import { Download } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export async function DataExportCard({ status }: { status?: string }) {
  const t = await getTranslations('security.dataExport')

  return (
    <SectionCard
      title={t('title')}
      description={t('description')}
      action={
        <Button asChild variant="outline" className="rounded-full">
          <a href="/account/export" download>
            <Download />
            {t('download')}
          </a>
        </Button>
      }
    >
      <p className="text-sm text-muted-foreground">{t('contents')}</p>
      {status === 'limited' && (
        <p className="mt-3 text-sm text-destructive">{t('limited')}</p>
      )}
      {status === 'failed' && (
        <p className="mt-3 text-sm text-destructive">{t('failed')}</p>
      )}
    </SectionCard>
  )
}
