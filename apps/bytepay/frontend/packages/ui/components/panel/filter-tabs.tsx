import Link from 'next/link'

import { cn } from '@/lib/utils'

interface FilterTabsProps {
  /** Base path the tabs link to, e.g. "/services". */
  path: string
  /** Query parameter the tabs set. */
  param: string
  current: string | undefined
  options: { value: string | undefined; label: React.ReactNode }[]
}

/** Link-based filter tabs: server-rendered, shareable URLs, back button works. */
export function FilterTabs({ path, param, current, options }: FilterTabsProps) {
  return (
    <nav className="-mb-px flex gap-1 overflow-x-auto border-b border-border/60">
      {options.map((option) => {
        const active = option.value === current
        const href = option.value ? `${path}?${new URLSearchParams({ [param]: option.value })}` : path
        return (
          <Link
            key={option.value ?? 'all'}
            href={href}
            aria-current={active ? 'page' : undefined}
            className={cn(
              'whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium transition-colors',
              active
                ? 'border-primary text-foreground'
                : 'border-transparent text-muted-foreground hover:border-border hover:text-foreground'
            )}
          >
            {option.label}
          </Link>
        )
      })}
    </nav>
  )
}
