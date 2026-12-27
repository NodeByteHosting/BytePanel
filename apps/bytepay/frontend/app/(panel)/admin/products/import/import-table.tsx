'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type {
  AdminDedicatedImport,
  AdminDedicatedProduct,
} from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/packages/ui/components/ui/dialog'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { Download, Search } from 'lucide-react'
import { useFormatter, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { importDedicatedAction } from '../../system-actions'

const UNITS = ['month', 'year', 'week', 'day'] as const

export function ImportTable({ data }: { data: AdminDedicatedImport }) {
  const t = useTranslations('admin.dedicatedImport')
  const format = useFormatter()
  const router = useRouter()
  const [source, setSource] = useState<'new' | 'market'>('new')
  const [filter, setFilter] = useState('')
  const [markup, setMarkup] = useState('20')
  const [picked, setPicked] = useState<AdminDedicatedProduct | null>(null)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [rowMarkup, setRowMarkup] = useState('20')
  const [category, setCategory] = useState('')
  const [currency, setCurrency] = useState(
    data.currencies.includes('EUR') ? 'EUR' : (data.currencies[0] ?? 'EUR')
  )
  const [period, setPeriod] = useState('1')
  const [unit, setUnit] = useState<(typeof UNITS)[number]>('month')
  const [hidden, setHidden] = useState(true)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [pending, start] = useTransition()

  const euro = (value: number) =>
    format.number(value, { style: 'currency', currency: 'EUR' })
  const withMarkup = (value: number, percent: string) =>
    Math.round(value * (1 + (Number(percent) || 0) / 100) * 100) / 100

  const needle = filter.trim().toLowerCase()
  const rows = data.products.filter(
    (product) =>
      product.source === source &&
      (!needle ||
        `${product.name} ${product.specs.join(' ')}`
          .toLowerCase()
          .includes(needle))
  )

  const open = (product: AdminDedicatedProduct) => {
    setPicked(product)
    setName(product.name)
    setDescription(
      [...product.specs, product.traffic].filter(Boolean).join('\n')
    )
    setRowMarkup(markup)
    setErrors({})
  }

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!picked) return
    start(async () => {
      const result = await importDedicatedAction({
        source_id: picked.id,
        name: name.trim(),
        description,
        category_id: category ? Number(category) : null,
        markup: Number(rowMarkup) || 0,
        billing_period: Number(period) || 1,
        billing_unit: unit,
        currency_code: currency,
        hidden,
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      toast.success(t('imported', { name }))
      setPicked(null)
      router.push(`/admin/products/${result.data.id}`)
    })
  }

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex rounded-full bg-muted/60 p-0.5 text-sm font-medium">
          {(['new', 'market'] as const).map((entry) => (
            <button
              key={entry}
              type="button"
              onClick={() => setSource(entry)}
              className={cn(
                'rounded-full px-3.5 py-1.5 transition-colors',
                source === entry
                  ? 'bg-background text-foreground shadow-sm'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t(`sources.${entry}`)}
            </button>
          ))}
        </div>
        <div className="relative min-w-0 flex-1 basis-48">
          <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            value={filter}
            onChange={(event) => setFilter(event.target.value)}
            placeholder={t('filter')}
            className="h-10 pl-9"
          />
        </div>
        <label className="flex items-center gap-2 text-sm">
          <span className="text-muted-foreground">{t('markup')}</span>
          <div className="relative">
            <Input
              type="number"
              min={0}
              max={10000}
              step={0.5}
              value={markup}
              onChange={(event) => setMarkup(event.target.value)}
              className="h-10 w-24 pr-7"
            />
            <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-muted-foreground">
              %
            </span>
          </div>
        </label>
      </div>

      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border/80 px-6 py-10 text-center text-sm text-muted-foreground">
          {t('empty')}
        </p>
      ) : (
        <ul className="grid gap-3 md:grid-cols-2">
          {rows.map((product) => (
            <li
              key={product.id}
              className="grid gap-3 rounded-xl border border-border/60 bg-card/60 p-4"
            >
              <div className="min-w-0">
                <p className="truncate font-semibold">{product.name}</p>
                {product.specs.length > 0 && (
                  <p className="text-xs text-muted-foreground">
                    {[...product.specs, product.traffic]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                )}
              </div>
              <div className="flex flex-wrap items-end justify-between gap-3">
                <dl className="flex gap-5 text-sm">
                  <div>
                    <dt className="text-xs text-muted-foreground">
                      {t('cost')}
                    </dt>
                    <dd className="font-medium tabular-nums">
                      {product.price > 0 ? euro(product.price) : '—'}
                      {product.setup_fee > 0 && (
                        <span className="ml-1 text-xs text-muted-foreground">
                          {t('plusSetup', { amount: euro(product.setup_fee) })}
                        </span>
                      )}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-xs text-muted-foreground">
                      {t('yourPrice')}
                    </dt>
                    <dd className="font-semibold tabular-nums text-primary">
                      {euro(withMarkup(product.price, markup))}
                    </dd>
                  </div>
                </dl>
                <Button
                  size="sm"
                  variant="outline"
                  className="rounded-full"
                  onClick={() => open(product)}
                >
                  <Download className="size-3.5" />
                  {t('import')}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}

      <Dialog open={!!picked} onOpenChange={(next) => !next && setPicked(null)}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{t('importTitle')}</DialogTitle>
            <DialogDescription>{t('importHint')}</DialogDescription>
          </DialogHeader>
          {picked && (
            <form onSubmit={submit} className="grid gap-4">
              <div className="grid gap-2">
                <Label htmlFor="import-name">{t('name')}</Label>
                <Input
                  id="import-name"
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  className="h-11"
                  required
                />
                {errors.name && (
                  <p className="text-sm text-destructive">{errors.name}</p>
                )}
              </div>
              <div className="grid gap-2">
                <Label htmlFor="import-description">{t('description')}</Label>
                <Textarea
                  id="import-description"
                  value={description}
                  onChange={(event) => setDescription(event.target.value)}
                  rows={4}
                  className="font-mono text-xs"
                />
              </div>
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="import-category">{t('category')}</Label>
                  <Select value={category} onValueChange={setCategory}>
                    <SelectTrigger id="import-category" className="h-11 w-full">
                      <SelectValue placeholder={t('pickCategory')} />
                    </SelectTrigger>
                    <SelectContent>
                      {data.categories.map((entry) => (
                        <SelectItem key={entry.id} value={String(entry.id)}>
                          {entry.name}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {errors.category_id && (
                    <p className="text-sm text-destructive">
                      {errors.category_id}
                    </p>
                  )}
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="import-markup">{t('markup')}</Label>
                  <Input
                    id="import-markup"
                    type="number"
                    min={0}
                    max={10000}
                    step={0.5}
                    value={rowMarkup}
                    onChange={(event) => setRowMarkup(event.target.value)}
                    className="h-11"
                  />
                </div>
              </div>
              <div className="grid gap-4 sm:grid-cols-[5rem_minmax(0,1fr)_6rem]">
                <div className="grid gap-2">
                  <Label htmlFor="import-period">{t('every')}</Label>
                  <Input
                    id="import-period"
                    type="number"
                    min={1}
                    value={period}
                    onChange={(event) => setPeriod(event.target.value)}
                    className="h-11"
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="import-unit">{t('unit')}</Label>
                  <Select
                    value={unit}
                    onValueChange={(value) =>
                      setUnit(value as (typeof UNITS)[number])
                    }
                  >
                    <SelectTrigger id="import-unit" className="h-11 w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {UNITS.map((entry) => (
                        <SelectItem key={entry} value={entry}>
                          {t(`units.${entry}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="import-currency">{t('currency')}</Label>
                  <Select value={currency} onValueChange={setCurrency}>
                    <SelectTrigger id="import-currency" className="h-11 w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {data.currencies.map((code) => (
                        <SelectItem key={code} value={code}>
                          {code}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <p className="rounded-xl bg-muted/50 px-4 py-3 text-sm">
                {t('pricePreview', {
                  price: euro(withMarkup(picked.price, rowMarkup)),
                  setup:
                    picked.setup_fee > 0
                      ? euro(withMarkup(picked.setup_fee, rowMarkup))
                      : '—',
                })}
              </p>
              <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
                <span>
                  <span className="block font-medium">{t('hidden')}</span>
                  <span className="text-xs text-muted-foreground">
                    {t('hiddenHint')}
                  </span>
                </span>
                <Switch checked={hidden} onCheckedChange={setHidden} />
              </label>
              {Object.entries(errors)
                .filter(([key]) => key !== 'name')
                .map(([key, message]) => (
                  <p key={key} className="text-sm text-destructive">
                    {message}
                  </p>
                ))}
              <Button
                type="submit"
                className="h-11 rounded-full"
                disabled={pending}
              >
                {pending && <Spinner />}
                {t('createProduct')}
              </Button>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}
