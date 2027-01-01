'use client'

import { useState } from 'react'

import { usePathname, useRouter, useSearchParams } from 'next/navigation'

import type { AdminCategory } from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/packages/ui/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/packages/ui/components/ui/popover'
import { Check, ChevronsUpDown, FolderTree, X } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

export function CategoryFilter({
  categories,
  selected,
}: {
  categories: AdminCategory[]
  selected: number | undefined
}) {
  const t = useTranslations('admin.products')
  const router = useRouter()
  const pathname = usePathname()
  const params = useSearchParams()
  const [open, setOpen] = useState(false)

  const current = categories.find((category) => category.id === selected)
  const roots = categories.filter(
    (category) =>
      !category.parent ||
      !categories.some((other) => other.name === category.parent)
  )
  const childrenOf = (root: AdminCategory) =>
    categories.filter((category) => category.parent === root.name)

  const choose = (id: number | undefined) => {
    const next = new URLSearchParams(params)
    next.delete('page')
    if (id) next.set('category_id', String(id))
    else next.delete('category_id')
    setOpen(false)
    router.push(`${pathname}${next.size ? `?${next}` : ''}`)
  }

  const item = (category: AdminCategory, nested = false) => (
    <CommandItem
      key={category.id}
      value={`${category.name} ${category.parent ?? ''} ${category.id}`}
      onSelect={() => choose(category.id)}
      className={cn(nested && 'pl-7')}
    >
      <Check
        className={cn(
          'size-4',
          category.id === selected ? 'opacity-100' : 'opacity-0'
        )}
      />
      <span className="min-w-0 flex-1 truncate">{category.name}</span>
      <span className="text-xs tabular-nums text-muted-foreground">
        {category.products_count}
      </span>
    </CommandItem>
  )

  return (
    <div className="flex items-center gap-1">
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button
            type="button"
            variant="outline"
            role="combobox"
            aria-expanded={open}
            className={cn(
              'h-10 w-56 justify-between rounded-full font-normal',
              current && 'border-primary/60 text-primary'
            )}
          >
            <span className="flex min-w-0 items-center gap-2">
              <FolderTree className="size-4 shrink-0" />
              <span className="truncate">
                {current?.name ?? t('allCategories')}
              </span>
            </span>
            <ChevronsUpDown className="size-4 shrink-0 opacity-50" />
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-72 p-0" align="end">
          <Command>
            <CommandInput placeholder={t('findCategory')} />
            <CommandList>
              <CommandEmpty>{t('noCategory')}</CommandEmpty>
              <CommandGroup>
                <CommandItem value="__all" onSelect={() => choose(undefined)}>
                  <Check
                    className={cn(
                      'size-4',
                      selected ? 'opacity-0' : 'opacity-100'
                    )}
                  />
                  {t('allCategories')}
                </CommandItem>
              </CommandGroup>
              <CommandSeparator />
              {roots.map((root) => {
                const children = childrenOf(root)
                return children.length > 0 ? (
                  <CommandGroup key={root.id} heading={root.name}>
                    {item(root)}
                    {children.map((child) => item(child, true))}
                  </CommandGroup>
                ) : null
              })}
              <CommandGroup
                heading={
                  roots.some((root) => childrenOf(root).length > 0)
                    ? t('otherCategories')
                    : undefined
                }
              >
                {roots
                  .filter((root) => childrenOf(root).length === 0)
                  .map((root) => item(root))}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
      {current && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-9 rounded-full"
          aria-label={t('clearCategory')}
          onClick={() => choose(undefined)}
        >
          <X className="size-4" />
        </Button>
      )}
    </div>
  )
}
