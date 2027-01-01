import type React from 'react'

import Link from 'next/link'

import { ChevronLeft } from 'lucide-react'

interface PageHeaderProps {
  title: React.ReactNode
  description?: React.ReactNode
  /** Right-aligned actions (buttons). */
  actions?: React.ReactNode
  /** Back link shown above the title. */
  back?: { href: string; label: React.ReactNode }
  /** Inline element after the title (e.g. a status badge). */
  badge?: React.ReactNode
}

export function PageHeader({ title, description, actions, back, badge }: PageHeaderProps) {
  return (
    <div className="space-y-3">
      {back && (
        <Link
          href={back.href}
          className="inline-flex items-center gap-1 text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          <ChevronLeft className="size-4" />
          {back.label}
        </Link>
      )}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="truncate text-2xl font-bold tracking-tight sm:text-3xl">{title}</h1>
            {badge}
          </div>
          {description && <p className="text-muted-foreground">{description}</p>}
        </div>
        {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
      </div>
    </div>
  )
}
