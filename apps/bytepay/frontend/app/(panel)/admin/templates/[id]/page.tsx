import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminTemplate,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { TemplateForm } from './template-form'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminTemplate(id)).name } : {}
}

export default async function TemplatePage({ params }: Props) {
  const admin = await requireAdmin('admin.email_templates.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [template, t] = await Promise.all([
    getAdminTemplate(id),
    getTranslations('admin.templates'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/templates', label: t('title') }}
        title={template.name}
        description={template.key}
      />
      <TemplateForm
        template={template}
        canSave={can(admin, 'admin.email_templates.update')}
      />
    </>
  )
}
