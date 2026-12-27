'use client'

import { useState } from 'react'

import type {
  AdminExtensionField,
  ExtensionFieldValue,
} from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/packages/ui/components/ui/command'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/packages/ui/components/ui/popover'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import {
  AlertTriangle,
  Check,
  ChevronsUpDown,
  Info,
  KeyRound,
  X,
} from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

type Segment = { text: string; href?: string }

const decode = (value: string) =>
  value
    .replace(/&nbsp;/g, ' ')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#0?39;/g, "'")
    .replace(/&amp;/g, '&')

function plain(text: string): Segment[] {
  return decode(text.replace(/<br\s*\/?>/gi, ' ').replace(/<[^>]*>/g, ''))
    .split(/(https?:\/\/[^\s)]+)/g)
    .filter(Boolean)
    .map((part) =>
      /^https?:\/\//.test(part) ? { text: part, href: part } : { text: part }
    )
}

function segments(text: string): Segment[] {
  const result: Segment[] = []
  const anchor = /<a\s[^>]*href\s*=\s*["']([^"']+)["'][^>]*>([\s\S]*?)<\/a>/gi
  let last = 0
  for (const match of text.matchAll(anchor)) {
    result.push(...plain(text.slice(last, match.index)))
    const href = decode(match[1])
    const label = decode(match[2].replace(/<[^>]*>/g, '')).trim() || href
    result.push(
      /^https?:\/\//i.test(href) ? { text: label, href } : { text: label }
    )
    last = (match.index ?? 0) + match[0].length
  }
  result.push(...plain(text.slice(last)))
  return result
}

function RichText({ text }: { text: string }) {
  return segments(text).map((segment, index) =>
    segment.href ? (
      <a
        key={index}
        href={segment.href}
        target="_blank"
        rel="noreferrer"
        className="text-primary underline-offset-2 hover:underline"
      >
        {segment.text}
      </a>
    ) : (
      segment.text
    )
  )
}

function Description({ text, id }: { text: string | null; id: string }) {
  if (!text) return null
  return (
    <p id={id} className="text-xs text-muted-foreground">
      <RichText text={text} />
    </p>
  )
}

const EMPTY_OPTION = '__empty'

function SearchableSelect({
  id,
  value,
  options,
  onChange,
  placeholder,
  disabled,
  invalid,
}: {
  id: string
  value: string
  options: { value: string; label: string }[]
  onChange: (value: string) => void
  placeholder: string
  disabled?: boolean
  invalid?: boolean
}) {
  const t = useTranslations('admin.extensions')
  const [open, setOpen] = useState(false)
  const selected = options.find((option) => option.value === value)

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          type="button"
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-invalid={invalid ? true : undefined}
          disabled={disabled}
          className="h-11 w-full justify-between font-normal"
        >
          <span
            className={cn('truncate', !selected && 'text-muted-foreground')}
          >
            {selected?.label ?? placeholder}
          </span>
          <ChevronsUpDown className="size-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className="w-(--radix-popover-trigger-width) p-0"
        align="start"
      >
        <Command>
          <CommandInput placeholder={t('search')} />
          <CommandList>
            <CommandEmpty>{t('noMatch')}</CommandEmpty>
            {options.map((option) => (
              <CommandItem
                key={option.value || EMPTY_OPTION}
                value={`${option.label} ${option.value}`}
                onSelect={() => {
                  onChange(option.value)
                  setOpen(false)
                }}
              >
                <Check
                  className={cn(
                    'size-4',
                    option.value === value ? 'opacity-100' : 'opacity-0'
                  )}
                />
                <span className="truncate">{option.label}</span>
              </CommandItem>
            ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}

function TagsInput({
  id,
  value,
  onChange,
  placeholder,
  disabled,
}: {
  id: string
  value: string[]
  onChange: (value: string[]) => void
  placeholder?: string
  disabled?: boolean
}) {
  const [draft, setDraft] = useState('')
  const add = () => {
    const next = draft.trim()
    if (next && !value.includes(next)) onChange([...value, next])
    setDraft('')
  }

  return (
    <div className="flex min-h-11 flex-wrap items-center gap-1.5 rounded-md border border-input bg-transparent px-2 py-1.5 focus-within:ring-[3px] focus-within:ring-ring/50">
      {value.map((tag) => (
        <span
          key={tag}
          className="inline-flex items-center gap-1 rounded-full bg-muted px-2.5 py-0.5 text-xs"
        >
          {tag}
          <button
            type="button"
            onClick={() => onChange(value.filter((entry) => entry !== tag))}
            className="text-muted-foreground hover:text-foreground"
            aria-label={`Remove ${tag}`}
            disabled={disabled}
          >
            <X className="size-3" />
          </button>
        </span>
      ))}
      <input
        id={id}
        value={draft}
        disabled={disabled}
        onChange={(event) => setDraft(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter' || event.key === ',') {
            event.preventDefault()
            add()
          } else if (event.key === 'Backspace' && !draft && value.length)
            onChange(value.slice(0, -1))
        }}
        onBlur={add}
        placeholder={value.length ? undefined : placeholder}
        className="min-w-24 flex-1 bg-transparent px-1 text-sm outline-none placeholder:text-muted-foreground"
      />
    </div>
  )
}

export function ExtensionField({
  field,
  value,
  error,
  onChange,
  disabled,
  bare = false,
}: {
  field: AdminExtensionField
  value: ExtensionFieldValue | undefined
  error?: string
  onChange: (value: ExtensionFieldValue) => void
  disabled?: boolean
  bare?: boolean
}) {
  const t = useTranslations('admin.extensions')
  const id = `setting-${field.name}`
  const hintId = `${id}-hint`
  const locked = disabled || field.disabled

  if (field.type === 'error')
    return (
      <div className="flex gap-3 rounded-xl border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm sm:col-span-2">
        <AlertTriangle className="mt-0.5 size-4 shrink-0 text-destructive" />
        <div>
          <p className="font-medium">{field.label}</p>
          {field.description && (
            <p className="mt-1 text-xs text-muted-foreground">
              {field.description}
            </p>
          )}
        </div>
      </div>
    )

  if (field.type === 'placeholder')
    return (
      <div className="flex gap-3 rounded-xl border border-border/60 bg-muted/40 px-4 py-3 text-sm sm:col-span-2">
        <Info className="mt-0.5 size-4 shrink-0 text-primary" />
        <div className="min-w-0 space-y-1">
          <p className="font-medium">
            <RichText text={field.label} />
          </p>
          <Description text={field.description} id={hintId} />
        </div>
      </div>
    )

  if (field.type === 'unsupported')
    return (
      <div className="rounded-xl border border-dashed border-border/80 px-4 py-3 text-sm sm:col-span-2">
        <p className="font-medium">{field.label}</p>
        <p className="text-xs text-muted-foreground">{t('unsupported')}</p>
      </div>
    )

  if (field.type === 'checkbox')
    return (
      <div
        className={cn(
          'flex items-start justify-between gap-4 px-4 py-3',
          !bare && 'rounded-xl border border-border/60 sm:col-span-2'
        )}
      >
        <div className="min-w-0 space-y-1">
          <Label htmlFor={id}>{field.label}</Label>
          <Description text={field.description} id={hintId} />
          {error && <p className="text-sm text-destructive">{error}</p>}
        </div>
        <Switch
          id={id}
          checked={value === true}
          onCheckedChange={(checked) => onChange(checked)}
          disabled={locked}
          aria-describedby={field.description ? hintId : undefined}
        />
      </div>
    )

  const wide =
    field.type === 'textarea' ||
    field.type === 'tags' ||
    (field.type === 'select' && field.multiple)

  let control: React.ReactNode
  if (field.type === 'textarea') {
    control = (
      <Textarea
        id={id}
        value={typeof value === 'string' ? value : ''}
        onChange={(event) => onChange(event.target.value)}
        placeholder={field.placeholder ?? undefined}
        disabled={locked}
        rows={5}
        aria-invalid={error ? true : undefined}
      />
    )
  } else if (field.type === 'tags') {
    control = (
      <TagsInput
        id={id}
        value={Array.isArray(value) ? value : []}
        onChange={onChange}
        placeholder={field.placeholder ?? t('tagsPlaceholder')}
        disabled={locked}
      />
    )
  } else if (field.type === 'select' && field.multiple) {
    const selected = Array.isArray(value) ? value : []
    control = (
      <div className="flex flex-wrap gap-2">
        {field.options?.map((option) => {
          const on = selected.includes(option.value)
          return (
            <label
              key={option.value}
              className={cn(
                'flex cursor-pointer items-center gap-2 rounded-full border px-3 py-1.5 text-sm transition-colors',
                on
                  ? 'border-primary bg-primary/10'
                  : 'border-border/60 hover:border-border'
              )}
            >
              <Checkbox
                checked={on}
                disabled={locked}
                onCheckedChange={(checked) =>
                  onChange(
                    checked
                      ? [...selected, option.value]
                      : selected.filter((entry) => entry !== option.value)
                  )
                }
              />
              {option.label}
            </label>
          )
        })}
      </div>
    )
  } else if (field.type === 'select' && (field.options?.length ?? 0) > 12) {
    control = (
      <SearchableSelect
        id={id}
        value={typeof value === 'string' ? value : ''}
        options={field.options ?? []}
        onChange={onChange}
        placeholder={field.placeholder ?? t('choose')}
        disabled={locked}
        invalid={!!error}
      />
    )
  } else if (field.type === 'select') {
    const hasEmpty = field.options?.some((option) => option.value === '')
    const current = typeof value === 'string' ? value : ''
    control = (
      <Select
        value={current === '' ? (hasEmpty ? EMPTY_OPTION : undefined) : current}
        onValueChange={(next) => onChange(next === EMPTY_OPTION ? '' : next)}
        disabled={locked}
      >
        <SelectTrigger
          id={id}
          className="h-11 w-full"
          aria-invalid={error ? true : undefined}
        >
          <SelectValue placeholder={field.placeholder ?? t('choose')} />
        </SelectTrigger>
        <SelectContent>
          {field.options?.map((option) => (
            <SelectItem
              key={option.value || EMPTY_OPTION}
              value={option.value || EMPTY_OPTION}
            >
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    )
  } else {
    const inputType =
      field.secret || field.type === 'password'
        ? 'password'
        : field.type === 'text'
          ? 'text'
          : field.type
    control = (
      <div className="relative flex items-center">
        {field.prefix && (
          <span className="pointer-events-none absolute left-3 text-sm text-muted-foreground">
            {field.prefix}
          </span>
        )}
        <Input
          id={id}
          type={inputType}
          value={typeof value === 'string' ? value : ''}
          onChange={(event) => onChange(event.target.value)}
          placeholder={
            field.secret && field.has_value
              ? t('secretSaved')
              : (field.placeholder ?? undefined)
          }
          disabled={locked}
          autoComplete={field.secret ? 'new-password' : 'off'}
          spellCheck={false}
          aria-invalid={error ? true : undefined}
          aria-describedby={field.description ? hintId : undefined}
          className={cn(
            'h-11',
            field.type === 'color' && 'w-20 p-1',
            field.prefix && 'pl-9',
            field.suffix && 'pr-14',
            field.secret && 'font-mono'
          )}
        />
        {field.suffix && (
          <span className="pointer-events-none absolute right-3 text-sm text-muted-foreground">
            {field.suffix}
          </span>
        )}
      </div>
    )
  }

  return (
    <div className={cn('grid content-start gap-2', wide && 'sm:col-span-2')}>
      <div className="flex items-center justify-between gap-2">
        <Label htmlFor={id}>
          {field.label}
          {field.required && !(field.secret && field.has_value) && (
            <span className="text-destructive"> *</span>
          )}
        </Label>
        {field.secret && (
          <span
            className={cn(
              'inline-flex items-center gap-1 text-xs',
              field.has_value
                ? 'text-emerald-600 dark:text-emerald-400'
                : 'text-muted-foreground'
            )}
          >
            <KeyRound className="size-3" />
            {field.has_value ? t('secretSet') : t('secretEmpty')}
          </span>
        )}
      </div>
      {control}
      {error ? (
        <p className="text-sm text-destructive">{error}</p>
      ) : (
        <Description text={field.description} id={hintId} />
      )}
      {field.secret &&
        field.has_value &&
        typeof value === 'string' &&
        value !== '' && (
          <Button
            type="button"
            variant="link"
            size="sm"
            className="h-auto justify-self-start p-0 text-xs"
            onClick={() => onChange('')}
          >
            {t('keepSecret')}
          </Button>
        )}
    </div>
  )
}
