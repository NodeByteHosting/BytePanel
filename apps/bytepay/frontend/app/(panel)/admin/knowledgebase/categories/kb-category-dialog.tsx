'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { AdminKbCategory } from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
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
import { Pencil, Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { saveKbCategoryAction } from '../../content-actions'
import { categoryOptions, descendants, slugify } from '../kb-utils'

const NONE = 'none'

export function KbCategoryDialog({
  category,
  categories,
}: {
  category: AdminKbCategory | null
  categories: AdminKbCategory[]
}) {
  const t = useTranslations('admin.knowledgebase')
  const tContent = useTranslations('admin.content')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState(category?.name ?? '')
  const [slug, setSlug] = useState(category?.slug ?? '')
  const [touched, setTouched] = useState(!!category)
  const [description, setDescription] = useState(category?.description ?? '')
  const [parent, setParent] = useState(
    category?.parent_id ? String(category.parent_id) : NONE
  )
  const [sort, setSort] = useState(category?.sort_order?.toString() ?? '0')
  const [active, setActive] = useState(category?.is_active ?? true)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({
    name,
    slug,
    description,
    parent,
    sort,
    active,
  })
  const [pending, start] = useTransition()

  const blocked = category
    ? descendants(categories, category.id)
    : new Set<number>()

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveKbCategoryAction(category?.id ?? null, {
        name: name.trim(),
        slug: slug.trim(),
        description,
        parent_id: parent === NONE ? null : Number(parent),
        sort_order: sort === '' ? null : Number(sort),
        is_active: active,
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      markSaved()
      toast.success(result.message)
      setErrors({})
      if (!category) {
        setName('')
        setSlug('')
        setTouched(false)
        setDescription('')
        setParent(NONE)
        setSort('0')
        setActive(true)
      }
      setOpen(false)
      router.refresh()
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {category ? (
          <Button
            variant="ghost"
            size="icon"
            className="size-8 rounded-full text-muted-foreground"
            aria-label={tCommon('edit')}
          >
            <Pencil className="size-4" />
          </Button>
        ) : (
          <Button className="rounded-full">
            <Plus className="size-4" />
            {t('newCategory')}
          </Button>
        )}
      </DialogTrigger>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {category
              ? tContent('editTitle', { name: category.name })
              : t('newCategory')}
          </DialogTitle>
          <DialogDescription>{t('categoryHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-2">
              <Label htmlFor="kb-category-name">{t('categoryName')}</Label>
              <Input
                id="kb-category-name"
                value={name}
                onChange={(event) => {
                  setName(event.target.value)
                  if (!touched) setSlug(slugify(event.target.value))
                }}
                className="h-11"
                required
              />
              {errors.name && (
                <p className="text-sm text-destructive">{errors.name}</p>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="kb-category-slug">{tContent('slug')}</Label>
              <Input
                id="kb-category-slug"
                value={slug}
                onChange={(event) => {
                  setSlug(slugify(event.target.value) || event.target.value)
                  setTouched(true)
                }}
                className="h-11 font-mono"
                required
              />
              {errors.slug && (
                <p className="text-sm text-destructive">{errors.slug}</p>
              )}
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_6rem]">
            <div className="grid gap-2">
              <Label htmlFor="kb-category-parent">{t('parent')}</Label>
              <Select value={parent} onValueChange={setParent}>
                <SelectTrigger id="kb-category-parent" className="h-11 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={NONE}>{t('topLevel')}</SelectItem>
                  {categoryOptions(categories)
                    .filter(({ category: entry }) => !blocked.has(entry.id))
                    .map(({ category: entry, label }) => (
                      <SelectItem key={entry.id} value={String(entry.id)}>
                        {label}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
              {errors.parent_id && (
                <p className="text-sm text-destructive">{errors.parent_id}</p>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="kb-category-sort">{tContent('order')}</Label>
              <Input
                id="kb-category-sort"
                type="number"
                min={0}
                value={sort}
                onChange={(event) => setSort(event.target.value)}
                className="h-11"
              />
            </div>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="kb-category-description">
              {t('categoryDescription')}
            </Label>
            <Textarea
              id="kb-category-description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              rows={3}
            />
          </div>
          <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
            <span>
              <span className="block font-medium">{tContent('visible')}</span>
              <span className="text-xs text-muted-foreground">
                {t('categoryVisibleHint')}
              </span>
            </span>
            <Switch checked={active} onCheckedChange={setActive} />
          </label>
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending || (!!category && !dirty)}
          >
            {pending && <Spinner />}
            {category ? tCommon('save') : t('createCategory')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
