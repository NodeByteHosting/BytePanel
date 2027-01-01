'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { AdminCategory } from '@/packages/core/types/admin'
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
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { Pencil, Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { ImageUpload } from '../_components/image-upload'
import { saveCategoryAction } from '../config-actions'

const NONE = 'none'
const slugify = (value: string) =>
  value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')

function descendants(categories: AdminCategory[], id: number): Set<number> {
  const found = new Set<number>([id])
  let grew = true
  while (grew) {
    grew = false
    for (const category of categories) {
      if (
        category.parent_id &&
        found.has(category.parent_id) &&
        !found.has(category.id)
      ) {
        found.add(category.id)
        grew = true
      }
    }
  }
  return found
}

export function CategoryDialog({
  category,
  categories,
}: {
  category: AdminCategory | null
  categories: AdminCategory[]
}) {
  const t = useTranslations('admin.categories')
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
  const [sort, setSort] = useState(category?.sort?.toString() ?? '')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({
    name,
    slug,
    description,
    parent,
    sort,
  })
  const [pending, start] = useTransition()

  const blocked = category
    ? descendants(categories, category.id)
    : new Set<number>()

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveCategoryAction(category?.id ?? null, {
        name: name.trim(),
        slug: slug.trim(),
        description,
        parent_id: parent === NONE ? null : Number(parent),
        sort: sort === '' ? null : Number(sort),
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
        setOpen(false)
      }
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
            {t('new')}
          </Button>
        )}
      </DialogTrigger>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {category ? t('editTitle', { name: category.name }) : t('new')}
          </DialogTitle>
          <DialogDescription>{t('dialogHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-2">
              <Label htmlFor="category-name">{t('name')}</Label>
              <Input
                id="category-name"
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
              <Label htmlFor="category-slug">{t('slug')}</Label>
              <Input
                id="category-slug"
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
              <Label htmlFor="category-parent">{t('parent')}</Label>
              <Select value={parent} onValueChange={setParent}>
                <SelectTrigger id="category-parent" className="h-11 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={NONE}>{t('topLevel')}</SelectItem>
                  {categories
                    .filter((entry) => !blocked.has(entry.id))
                    .map((entry) => (
                      <SelectItem key={entry.id} value={String(entry.id)}>
                        {entry.parent
                          ? `${entry.parent} › ${entry.name}`
                          : entry.name}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
              {errors.parent_id && (
                <p className="text-sm text-destructive">{errors.parent_id}</p>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="category-sort">{t('sort')}</Label>
              <Input
                id="category-sort"
                type="number"
                min={0}
                max={255}
                value={sort}
                onChange={(event) => setSort(event.target.value)}
                className="h-11"
              />
            </div>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="category-description">{t('description')}</Label>
            <Textarea
              id="category-description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              rows={4}
              className="font-mono text-xs"
            />
            <p className="text-xs text-muted-foreground">
              {t('descriptionHint')}
            </p>
          </div>
          {category ? (
            <div className="grid gap-2">
              <Label>{t('image')}</Label>
              <ImageUpload
                target="categories"
                id={category.id}
                imageUrl={category.image_url ?? null}
              />
            </div>
          ) : (
            <p className="text-xs text-muted-foreground">
              {t('imageAfterCreate')}
            </p>
          )}
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending || (!!category && !dirty)}
          >
            {pending && <Spinner />}
            {category ? tCommon('save') : t('create')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
