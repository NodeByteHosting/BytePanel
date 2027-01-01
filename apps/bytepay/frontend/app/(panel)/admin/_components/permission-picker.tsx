'use client'

import { useMemo, useState } from 'react'

import type { PermissionGroup } from '@/packages/core/types/admin'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Input } from '@/packages/ui/components/ui/input'
import { Search } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

export function PermissionPicker({
  catalog,
  selected,
  onChange,
  grantable = () => true,
  everything = false,
  error,
  notice,
}: {
  catalog: PermissionGroup[]
  selected: Set<string>
  onChange: (next: Set<string>) => void
  grantable?: (key: string) => boolean
  everything?: boolean
  error?: string
  notice?: React.ReactNode
}) {
  const t = useTranslations('admin.roles')
  const [filter, setFilter] = useState('')

  const groups = useMemo(() => {
    const needle = filter.trim().toLowerCase()
    if (!needle) return catalog
    return catalog
      .map((group) => ({
        ...group,
        permissions: group.label.toLowerCase().includes(needle)
          ? group.permissions
          : group.permissions.filter((permission) =>
              `${permission.label} ${permission.key}`
                .toLowerCase()
                .includes(needle)
            ),
      }))
      .filter((group) => group.permissions.length > 0)
  }, [catalog, filter])

  const total = catalog.reduce(
    (sum, group) => sum + group.permissions.length,
    0
  )
  const count = [...selected].filter((key) => key !== '*').length

  const toggle = (keys: string[], on: boolean) => {
    const next = new Set(selected)
    for (const key of keys) {
      if (!grantable(key)) continue
      if (on) next.add(key)
      else next.delete(key)
    }
    onChange(next)
  }

  return (
    <div
      className={cn(
        'grid gap-4',
        everything && 'pointer-events-none opacity-50'
      )}
      aria-disabled={everything}
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm">
          <span className="font-semibold">{t('permissions')}</span>{' '}
          <span className="text-muted-foreground">
            {everything
              ? t('everything')
              : t('selectedCount', { count, total })}
          </span>
        </p>
        <div className="relative w-full sm:w-64">
          <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            value={filter}
            onChange={(event) => setFilter(event.target.value)}
            placeholder={t('filter')}
            aria-label={t('filter')}
            className="h-9 pl-9"
          />
        </div>
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      {notice}

      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {groups.map((group) => {
          const keys = group.permissions.map((permission) => permission.key)
          const on = keys.filter((key) => selected.has(key)).length
          const state =
            on === 0 ? false : on === keys.length ? true : 'indeterminate'
          return (
            <div
              key={group.key}
              className="rounded-xl border border-border/60 bg-card/40"
            >
              <label className="flex cursor-pointer items-center gap-3 border-b border-border/60 px-4 py-2.5">
                <Checkbox
                  checked={state}
                  onCheckedChange={(checked) => toggle(keys, checked === true)}
                  disabled={!keys.some(grantable)}
                  aria-label={t('toggleGroup', { group: group.label })}
                />
                <span className="flex-1 text-sm font-medium">
                  {group.label}
                </span>
                <span className="text-xs tabular-nums text-muted-foreground">
                  {on}/{keys.length}
                </span>
              </label>
              <div className="grid gap-0.5 p-2">
                {group.permissions.map((permission) => (
                  <label
                    key={permission.key}
                    className={cn(
                      'flex items-center gap-3 rounded-lg px-2 py-1.5 text-sm',
                      grantable(permission.key)
                        ? 'cursor-pointer hover:bg-muted/60'
                        : 'cursor-not-allowed opacity-50'
                    )}
                    title={
                      grantable(permission.key) ? permission.key : t('notYours')
                    }
                  >
                    <Checkbox
                      checked={selected.has(permission.key)}
                      disabled={!grantable(permission.key)}
                      onCheckedChange={(checked) =>
                        toggle([permission.key], checked === true)
                      }
                    />
                    {permission.label}
                  </label>
                ))}
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
