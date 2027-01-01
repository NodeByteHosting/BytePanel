import type { Metadata } from 'next'
import Link from 'next/link'

import {
  listAdminTemplates,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { BellRing, ChevronRight, Mail } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.templates')
  return { title: t('title') }
}

export default async function TemplatesPage() {
  await requireAdmin('admin.email_templates.viewAny')
  const [templates, t] = await Promise.all([
    listAdminTemplates(),
    getTranslations('admin.templates'),
  ])

  return (
    <>
      <PageHeader title={t('title')} description={t('subtitle')} />
      <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
        {templates.map((template) => (
          <li key={template.id}>
            <Link
              href={`/admin/templates/${template.id}`}
              className={cn(
                'group flex items-center gap-4 px-4 py-3 transition-colors hover:bg-muted/40',
                !template.enabled && 'opacity-60'
              )}
            >
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{template.name}</p>
                <p className="truncate text-xs text-muted-foreground">
                  {template.subject}
                </p>
              </div>
              <span className="hidden items-center gap-3 text-xs text-muted-foreground sm:flex">
                <span
                  className={cn(
                    'inline-flex items-center gap-1',
                    template.mail_enabled === 'never' && 'line-through'
                  )}
                >
                  <Mail className="size-3.5" />
                  {t(`statuses.${template.mail_enabled}`)}
                </span>
                <span
                  className={cn(
                    'inline-flex items-center gap-1',
                    template.in_app_enabled === 'never' && 'line-through'
                  )}
                >
                  <BellRing className="size-3.5" />
                  {t(`statuses.${template.in_app_enabled}`)}
                </span>
              </span>
              {!template.enabled && (
                <span className="rounded-full bg-muted px-2 py-0.5 text-[11px] text-muted-foreground">
                  {t('off')}
                </span>
              )}
              <ChevronRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
            </Link>
          </li>
        ))}
      </ul>
    </>
  )
}
