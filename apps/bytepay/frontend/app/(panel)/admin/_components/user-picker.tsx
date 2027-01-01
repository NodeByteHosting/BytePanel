'use client'

import { useEffect, useState } from 'react'

import type { AdminUserRef } from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/packages/ui/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/packages/ui/components/ui/popover'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Check, ChevronsUpDown } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

import { searchUsersAction } from '../manage-actions'

export function UserPicker({
  id,
  value,
  onChange,
  disabled,
}: {
  id?: string
  value: AdminUserRef | null
  onChange: (user: AdminUserRef | null) => void
  disabled?: boolean
}) {
  const t = useTranslations('admin.manage')
  const tCommon = useTranslations('admin.common')
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [results, setResults] = useState<AdminUserRef[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!open) return
    let cancelled = false
    const timer = setTimeout(async () => {
      await Promise.resolve()
      if (cancelled) return
      setLoading(true)
      const users = await searchUsersAction(search)
      if (cancelled) return
      setResults(users)
      setLoading(false)
    }, 250)
    return () => {
      cancelled = true
      clearTimeout(timer)
    }
  }, [open, search])

  return (
    <Popover open={open} onOpenChange={setOpen} modal>
      <PopoverTrigger asChild>
        <Button
          id={id}
          type="button"
          variant="outline"
          role="combobox"
          aria-expanded={open}
          disabled={disabled}
          className="h-11 w-full justify-between font-normal"
        >
          <span
            className={cn('truncate', !value && 'text-muted-foreground')}
          >
            {value ? `${value.name} · ${value.email}` : t('pickCustomer')}
          </span>
          <ChevronsUpDown className="size-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className="w-(--radix-popover-trigger-width) p-0"
        align="start"
      >
        <Command shouldFilter={false}>
          <CommandInput
            placeholder={t('findCustomer')}
            value={search}
            onValueChange={setSearch}
          />
          <CommandList>
            {loading && results.length === 0 ? (
              <div className="flex justify-center py-6">
                <Spinner />
              </div>
            ) : (
              <CommandEmpty>{tCommon('noResults')}</CommandEmpty>
            )}
            {results.map((user) => (
              <CommandItem
                key={user.id}
                value={String(user.id)}
                onSelect={() => {
                  onChange(user)
                  setOpen(false)
                }}
              >
                <Check
                  className={cn(
                    'size-4',
                    value?.id === user.id ? 'opacity-100' : 'opacity-0'
                  )}
                />
                <span className="min-w-0">
                  <span className="block truncate">{user.name}</span>
                  <span className="block truncate text-xs text-muted-foreground">
                    #{user.id} · {user.email}
                  </span>
                </span>
              </CommandItem>
            ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
