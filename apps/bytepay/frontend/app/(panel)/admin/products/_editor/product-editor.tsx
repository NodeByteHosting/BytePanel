'use client'

import { useMemo, useRef, useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminExtensionField,
  AdminProductDetail,
  AdminProductOptions,
  ExtensionFieldValue,
} from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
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
import { Search } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { ContentEditor } from '../../_components/content-editor'
import { ImageUpload } from '../../_components/image-upload'
import {
  type ProductPayload,
  productSchemaAction,
  saveProductAction,
} from '../../config-actions'
import { ExtensionField } from '../../extensions/_components/extension-field'
import { type EditablePlan, PlanEditor } from './plan-editor'

type Values = Record<string, ExtensionFieldValue>

const NO_SERVER = 'none'

const slugify = (value: string) =>
  value
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')

const serverValues = (fields: AdminExtensionField[], previous: Values = {}) =>
  Object.fromEntries(
    fields
      .filter(
        (field) => !['placeholder', 'unsupported', 'error'].includes(field.type)
      )
      .map((field) => [
        field.name,
        field.name in previous
          ? previous[field.name]
          : field.secret
            ? ''
            : (field.value ?? null),
      ])
  )

function Section({
  id,
  title,
  description,
  children,
}: {
  id: string
  title: string
  description?: string
  children: React.ReactNode
}) {
  return (
    <section
      id={id}
      className="scroll-mt-24 rounded-2xl border border-border/60 bg-card/60"
    >
      <header className="border-b border-border/60 px-5 py-4">
        <h2 className="font-semibold">{title}</h2>
        {description && (
          <p className="mt-0.5 text-xs text-muted-foreground">{description}</p>
        )}
      </header>
      <div className="p-5">{children}</div>
    </section>
  )
}

function FieldError({ message }: { message?: string }) {
  return message ? <p className="text-sm text-destructive">{message}</p> : null
}

export function ProductEditor({
  product,
  options,
  canSave,
}: {
  product: AdminProductDetail | null
  options: AdminProductOptions
  canSave: boolean
}) {
  const t = useTranslations('admin.productEditor')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const keySeed = useRef(0)
  const nextKey = () => `plan-${keySeed.current++}`

  const [name, setName] = useState(product?.name ?? '')
  const [slug, setSlug] = useState(product?.slug ?? '')
  const [slugTouched, setSlugTouched] = useState(!!product)
  const [categoryId, setCategoryId] = useState<number | null>(
    product?.category_id ?? null
  )
  const [description, setDescription] = useState(product?.description ?? '')
  const [stock, setStock] = useState(product?.stock?.toString() ?? '')
  const [perUser, setPerUser] = useState(
    product?.per_user_limit?.toString() ?? ''
  )
  const [allowQuantity, setAllowQuantity] = useState<string>(
    product?.allow_quantity ?? 'disabled'
  )
  const [emailTemplate, setEmailTemplate] = useState(
    product?.email_template ?? ''
  )
  const [hidden, setHidden] = useState(product?.hidden ?? !product)
  const [plans, setPlans] = useState<EditablePlan[]>(() =>
    product?.plans.length
      ? product.plans.map((plan) => ({ ...plan, key: `plan-${plan.id}` }))
      : [
          {
            key: 'plan-new',
            name: t('monthly'),
            type: 'recurring',
            billing_period: 1,
            billing_unit: 'month',
            prices: [
              {
                currency_code: options.default_currency,
                price: '',
                setup_fee: null,
              },
            ],
          },
        ]
  )
  const [upgrades, setUpgrades] = useState(
    () => new Set(product?.upgrade_ids ?? [])
  )
  const [upgradeFilter, setUpgradeFilter] = useState('')
  const [serverId, setServerId] = useState<number | null>(
    product?.server_id ?? null
  )
  const [serverFields, setServerFields] = useState<AdminExtensionField[]>(
    product?.server_fields ?? []
  )
  const [settings, setSettings] = useState<Values>(() =>
    serverValues(product?.server_fields ?? [])
  )
  const [loadingServer, setLoadingServer] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [saving, startSaving] = useTransition()
  const refreshTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const { dirty, markSaved } = useDirty({
    name,
    slug,
    categoryId,
    description,
    stock,
    perUser,
    allowQuantity,
    emailTemplate,
    hidden,
    plans: plans.map(({ key: _, ...plan }) => plan),
    upgrades,
    serverId,
    settings,
  })

  const loadServer = (id: number | null, values: Values, delay = 0) => {
    if (refreshTimer.current) clearTimeout(refreshTimer.current)
    if (!id) {
      setServerFields([])
      return
    }
    refreshTimer.current = setTimeout(async () => {
      setLoadingServer(true)
      const result = await productSchemaAction(id, product?.id ?? null, values)
      setLoadingServer(false)
      if (!result.ok) return void toast.error(result.error)
      setServerFields(result.data)
      setSettings((current) => serverValues(result.data, current))
    }, delay)
  }

  const otherProducts = useMemo(() => {
    const needle = upgradeFilter.trim().toLowerCase()
    return options.products.filter(
      (entry) =>
        entry.id !== product?.id &&
        (!needle || entry.name.toLowerCase().includes(needle))
    )
  }, [options.products, product?.id, upgradeFilter])

  const err = (key: string) => errors[key]
  const clear = (key: string) => setErrors(({ [key]: _, ...rest }) => rest)

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    const payload: ProductPayload = {
      name: name.trim(),
      slug: slug.trim(),
      category_id: categoryId,
      description,
      stock: stock === '' ? null : Number(stock),
      per_user_limit: perUser === '' ? null : Number(perUser),
      allow_quantity: allowQuantity,
      email_template: emailTemplate,
      hidden,
      plans: plans.map(({ key: _, services_count: __, ...plan }) => plan),
      upgrade_ids: [...upgrades],
      server_id: serverId,
      settings: serverId ? settings : {},
    }
    startSaving(async () => {
      const result = await saveProductAction(product?.id ?? null, payload)
      if (!result.ok) {
        const fieldErrors: Record<string, string> = {}
        for (const [key, message] of Object.entries(result.fieldErrors))
          fieldErrors[key.replace(/^settings\./, 'settings:')] = message
        setErrors(fieldErrors)
        toast.error(result.error ?? t('fixErrors'))
        document
          .querySelector('[aria-invalid=true], .text-destructive')
          ?.scrollIntoView({ behavior: 'smooth', block: 'center' })
        return
      }
      setErrors({})
      toast.success(result.message)
      if (!product) {
        router.push(`/admin/products/${result.data.id}`)
        return
      }
      setPlans(result.data.plans.map((plan) => ({ ...plan, key: nextKey() })))
      setServerFields(result.data.server_fields)
      setSettings(serverValues(result.data.server_fields))
      markSaved()
      router.refresh()
    })
  }

  const nav = [
    ['details', t('sections.details')],
    ['pricing', t('sections.pricing')],
    ['server', t('sections.server')],
    ['upgrades', t('sections.upgrades')],
  ] as const

  return (
    <form
      onSubmit={save}
      className="grid gap-6 lg:grid-cols-[11rem_minmax(0,1fr)]"
    >
      <nav className="hidden lg:block">
        <ul className="sticky top-24 grid gap-1 text-sm">
          {nav.map(([id, label]) => (
            <li key={id}>
              <a
                href={`#${id}`}
                className="block rounded-lg px-3 py-2 text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground"
              >
                {label}
              </a>
            </li>
          ))}
        </ul>
      </nav>

      <fieldset disabled={!canSave} className="grid min-w-0 gap-6">
        <Section id="details" title={t('sections.details')}>
          <div className="grid gap-5 sm:grid-cols-2">
            <div className="grid gap-2">
              <Label htmlFor="product-name">{t('name')}</Label>
              <Input
                id="product-name"
                value={name}
                onChange={(event) => {
                  setName(event.target.value)
                  if (!slugTouched) setSlug(slugify(event.target.value))
                  clear('name')
                }}
                className="h-11"
                required
                maxLength={255}
                aria-invalid={err('name') ? true : undefined}
              />
              <FieldError message={err('name')} />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-slug">{t('slug')}</Label>
              <Input
                id="product-slug"
                value={slug}
                onChange={(event) => {
                  setSlug(slugify(event.target.value) || event.target.value)
                  setSlugTouched(true)
                  clear('slug')
                }}
                className="h-11 font-mono"
                required
                aria-invalid={err('slug') ? true : undefined}
              />
              {err('slug') ? (
                <FieldError message={err('slug')} />
              ) : (
                <p className="truncate text-xs text-muted-foreground">
                  {t('slugHint', { slug: slug || '…' })}
                </p>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-category">{t('category')}</Label>
              <Select
                value={categoryId ? String(categoryId) : undefined}
                onValueChange={(value) => {
                  setCategoryId(Number(value))
                  clear('category_id')
                }}
              >
                <SelectTrigger
                  id="product-category"
                  className="h-11 w-full"
                  aria-invalid={err('category_id') ? true : undefined}
                >
                  <SelectValue placeholder={t('chooseCategory')} />
                </SelectTrigger>
                <SelectContent>
                  {options.categories.map((category) => (
                    <SelectItem key={category.id} value={String(category.id)}>
                      {category.parent
                        ? `${category.parent} › ${category.name}`
                        : category.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <FieldError message={err('category_id')} />
            </div>
            <div className="flex items-start justify-between gap-4 rounded-xl border border-border/60 px-4 py-3">
              <div className="space-y-1">
                <Label htmlFor="product-visible">{t('visible')}</Label>
                <p className="text-xs text-muted-foreground">
                  {hidden ? t('hiddenHint') : t('visibleHint')}
                </p>
              </div>
              <Switch
                id="product-visible"
                checked={!hidden}
                onCheckedChange={(on) => setHidden(!on)}
              />
            </div>

            <div className="grid gap-2 sm:col-span-2">
              <Label htmlFor="product-description">{t('description')}</Label>
              <ContentEditor
                id="product-description"
                value={description}
                onChange={setDescription}
                rows={8}
                invalid={!!err('description')}
                compact
              />
              <p className="text-xs text-muted-foreground">
                {t('descriptionHint')}
              </p>
              <FieldError message={err('description')} />
            </div>

            <div className="grid gap-2">
              <Label htmlFor="product-stock">{t('stock')}</Label>
              <Input
                id="product-stock"
                type="number"
                min={0}
                value={stock}
                onChange={(event) => setStock(event.target.value)}
                placeholder={t('unlimited')}
                className="h-11"
              />
              <FieldError message={err('stock')} />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-limit">{t('perUserLimit')}</Label>
              <Input
                id="product-limit"
                type="number"
                min={1}
                value={perUser}
                onChange={(event) => setPerUser(event.target.value)}
                placeholder={t('unlimited')}
                className="h-11"
              />
              <FieldError message={err('per_user_limit')} />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-quantity">{t('quantity')}</Label>
              <Select value={allowQuantity} onValueChange={setAllowQuantity}>
                <SelectTrigger id="product-quantity" className="h-11 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {(['disabled', 'separated', 'combined'] as const).map(
                    (value) => (
                      <SelectItem key={value} value={value}>
                        {t(`quantities.${value}`)}
                      </SelectItem>
                    )
                  )}
                </SelectContent>
              </Select>
              <p className="text-xs text-muted-foreground">
                {t(`quantityHints.${allowQuantity}`)}
              </p>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-email">{t('emailTemplate')}</Label>
              <Textarea
                id="product-email"
                value={emailTemplate}
                onChange={(event) => setEmailTemplate(event.target.value)}
                rows={3}
              />
              <p className="text-xs text-muted-foreground">
                {t('emailTemplateHint')}
              </p>
            </div>
            <div className="grid gap-2 sm:col-span-2">
              <Label>{t('image')}</Label>
              {product ? (
                <ImageUpload
                  target="products"
                  id={product.id}
                  imageUrl={product.image_url}
                  disabled={!canSave}
                />
              ) : (
                <p className="text-xs text-muted-foreground">
                  {t('imageAfterCreate')}
                </p>
              )}
            </div>
          </div>
        </Section>

        <Section
          id="pricing"
          title={t('sections.pricing')}
          description={t('pricingHint')}
        >
          <PlanEditor
            plans={plans}
            onChange={(next) => {
              setPlans(next)
              setErrors((current) =>
                Object.fromEntries(
                  Object.entries(current).filter(
                    ([key]) => !key.startsWith('plans')
                  )
                )
              )
            }}
            options={options}
            errors={errors}
            disabled={!canSave}
          />
        </Section>

        <Section
          id="server"
          title={t('sections.server')}
          description={t('serverHint')}
        >
          <div className="grid gap-5">
            <div className="grid gap-2 sm:max-w-sm">
              <Label htmlFor="product-server">{t('server')}</Label>
              <Select
                value={serverId ? String(serverId) : NO_SERVER}
                onValueChange={(value) => {
                  const id = value === NO_SERVER ? null : Number(value)
                  setServerId(id)
                  setSettings({})
                  clear('server_id')
                  loadServer(id, {})
                }}
              >
                <SelectTrigger id="product-server" className="h-11 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={NO_SERVER}>{t('noServer')}</SelectItem>
                  {options.servers.map((server) => (
                    <SelectItem key={server.id} value={String(server.id)}>
                      {server.name}
                      <span className="text-muted-foreground">
                        {' '}
                        · {server.extension}
                      </span>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <FieldError message={err('server_id')} />
            </div>

            {serverId &&
              (loadingServer && serverFields.length === 0 ? (
                <p className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Spinner />
                  {t('loadingServer')}
                </p>
              ) : (
                <div
                  className={cn(
                    'grid gap-5 sm:grid-cols-2',
                    loadingServer && 'opacity-60'
                  )}
                >
                  {serverFields.map((field) => (
                    <ExtensionField
                      key={field.name}
                      field={field}
                      value={settings[field.name]}
                      error={err(`settings:${field.name}`)}
                      onChange={(value) => {
                        const next = { ...settings, [field.name]: value }
                        setSettings(next)
                        clear(`settings:${field.name}`)
                        if (field.live) loadServer(serverId, next, 300)
                      }}
                    />
                  ))}
                </div>
              ))}
          </div>
        </Section>

        <Section
          id="upgrades"
          title={t('sections.upgrades')}
          description={t('upgradesHint')}
        >
          {options.products.length <= 1 ? (
            <p className="text-sm text-muted-foreground">{t('noUpgrades')}</p>
          ) : (
            <div className="overflow-hidden rounded-xl border border-border/60">
              <div className="relative border-b border-border/60">
                <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  type="search"
                  value={upgradeFilter}
                  onChange={(event) => setUpgradeFilter(event.target.value)}
                  placeholder={t('filterProducts')}
                  aria-label={t('filterProducts')}
                  className="h-10 rounded-none border-0 pl-9 shadow-none focus-visible:ring-0"
                />
              </div>
              <div className="grid max-h-64 gap-0.5 overflow-y-auto p-2 sm:grid-cols-2">
                {otherProducts.map((entry) => (
                  <label
                    key={entry.id}
                    className="flex cursor-pointer items-center gap-3 rounded-lg px-2 py-1.5 text-sm hover:bg-muted/60"
                  >
                    <Checkbox
                      checked={upgrades.has(entry.id)}
                      onCheckedChange={(checked) =>
                        setUpgrades((current) => {
                          const next = new Set(current)
                          if (checked) next.add(entry.id)
                          else next.delete(entry.id)
                          return next
                        })
                      }
                    />
                    <span className="truncate">{entry.name}</span>
                  </label>
                ))}
              </div>
            </div>
          )}
        </Section>

        {canSave ? (
          (!product || dirty || saving) && (
            <div className="sticky bottom-4 z-10 flex items-center justify-end gap-3 rounded-2xl border border-border/60 bg-background/90 p-3 shadow-lg backdrop-blur">
              {Object.keys(errors).length > 0 && (
                <p className="mr-auto text-sm text-destructive">
                  {t('errorsCount', { count: Object.keys(errors).length })}
                </p>
              )}
              <Button
                type="submit"
                className="h-11 rounded-full px-8"
                disabled={saving || loadingServer}
              >
                {saving && <Spinner />}
                {product ? tCommon('save') : t('create')}
              </Button>
            </div>
          )
        ) : (
          <p className="text-sm text-muted-foreground">
            {tCommon('noPermission')}
          </p>
        )}
      </fieldset>
    </form>
  )
}
