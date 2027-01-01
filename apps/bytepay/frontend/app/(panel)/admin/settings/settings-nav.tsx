'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'

import { cn } from '@/lib/utils'

import { SettingsIcon } from './settings-icons'

export function SettingsNav({
  groups,
  active,
  label,
}: {
  groups: { key: string; label: string }[]
  active: string
  label: string
}) {
  const router = useRouter()
  const href = (key: string) => `/admin/settings?tab=${key}`

  return (
    <>
      <div className="lg:hidden">
        <Select value={active} onValueChange={(key) => router.push(href(key))}>
          <SelectTrigger aria-label={label} className="h-11 w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {groups.map((group) => (
              <SelectItem key={group.key} value={group.key}>
                <SettingsIcon
                  group={group.key}
                  className="size-4 text-muted-foreground"
                />
                {group.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <nav
        aria-label={label}
        className="sticky top-20 hidden flex-col gap-0.5 self-start lg:flex"
      >
        {groups.map((group) => {
          const current = group.key === active
          return (
            <Link
              key={group.key}
              href={href(group.key)}
              aria-current={current ? 'page' : undefined}
              className={cn(
                'flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
                current
                  ? 'bg-primary/10 text-primary'
                  : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
              )}
            >
              <SettingsIcon group={group.key} className="size-4 shrink-0" />
              {group.label}
            </Link>
          )
        })}
      </nav>
    </>
  )
}
