import type React from 'react'

import Link from 'next/link'

import type { LucideIcon } from 'lucide-react'

import { cn } from '@/lib/utils'

interface StatCardProps {
  label: React.ReactNode
  value: React.ReactNode
  hint?: React.ReactNode
  icon: LucideIcon
  href?: string
  tone?: 'primary' | 'success' | 'warning' | 'danger'
}

const TONES = {
  primary: 'bg-primary/10 text-primary',
  success: 'bg-emerald-500/10 text-emerald-500',
  warning: 'bg-amber-500/10 text-amber-500',
  danger: 'bg-destructive/10 text-destructive',
}

export function StatCard({
  label,
  value,
  hint,
  icon: Icon,
  href,
  tone = 'primary',
}: StatCardProps) {
  const body = (
    <>
      <div className="flex items-start justify-between gap-3">
        <p className="text-sm text-muted-foreground">{label}</p>
        <span
          className={cn(
            'flex size-9 items-center justify-center rounded-lg',
            TONES[tone]
          )}
        >
          <Icon className="size-4" />
        </span>
      </div>
      <p className="mt-2 text-2xl font-bold tabular-nums">{value}</p>
      {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
    </>
  )

  const className = 'block rounded-xl border border-border/60 bg-card/60 p-5'
  return href ? (
    <Link
      href={href}
      className={cn(className, 'transition-colors hover:border-primary/40')}
    >
      {body}
    </Link>
  ) : (
    <div className={className}>{body}</div>
  )
}
