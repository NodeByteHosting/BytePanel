import Link from 'next/link'

import type { LucideIcon } from 'lucide-react'

export function ContentHero({
  icon: Icon,
  badge,
  title,
  subtitle,
  children,
}: {
  icon: LucideIcon
  badge: string
  title: string
  subtitle?: string
  children?: React.ReactNode
}) {
  return (
    <section className="relative overflow-hidden rounded-3xl border border-border/60 bg-card/40 px-6 py-10 sm:px-10 sm:py-12">
      <div
        aria-hidden
        className="absolute inset-0 bg-linear-to-br from-primary/15 via-transparent to-accent/10"
      />
      <div
        aria-hidden
        className="absolute inset-0 bg-[linear-gradient(currentColor_1px,transparent_1px),linear-gradient(90deg,currentColor_1px,transparent_1px)] bg-size-[48px_48px] text-foreground/[0.03] mask-[radial-gradient(ellipse_70%_80%_at_80%_20%,black_30%,transparent_100%)]"
      />
      <div className="relative max-w-2xl space-y-4">
        <span className="inline-flex items-center gap-2 rounded-full border border-primary/20 bg-primary/10 px-3 py-1 text-xs font-medium text-primary">
          <Icon className="size-3.5" />
          {badge}
        </span>
        <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">
          {title}
        </h1>
        {subtitle && (
          <p className="text-lg text-muted-foreground">{subtitle}</p>
        )}
        {children}
      </div>
    </section>
  )
}

export function Breadcrumbs({
  items,
}: {
  items: { href?: string; label: string }[]
}) {
  return (
    <nav aria-label="Breadcrumb" className="text-sm text-muted-foreground">
      <ol className="flex flex-wrap items-center gap-1.5">
        {items.map((item, index) => (
          <li key={index} className="flex min-w-0 items-center gap-1.5">
            {index > 0 && <span aria-hidden>/</span>}
            {item.href ? (
              <Link
                href={item.href}
                className="truncate transition-colors hover:text-foreground"
              >
                {item.label}
              </Link>
            ) : (
              <span className="truncate text-foreground" aria-current="page">
                {item.label}
              </span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  )
}

export function RichContent({ html }: { html: string }) {
  return (
    <div
      className="prose prose-neutral max-w-none dark:prose-invert prose-headings:scroll-mt-24 prose-a:text-primary prose-img:rounded-xl prose-pre:rounded-xl"
      dangerouslySetInnerHTML={{ __html: html }}
    />
  )
}
