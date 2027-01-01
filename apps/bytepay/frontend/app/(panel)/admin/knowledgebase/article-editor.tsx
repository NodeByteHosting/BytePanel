'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type {
  AdminKbArticle,
  AdminKbCategory,
} from '@/packages/core/types/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { Button } from '@/packages/ui/components/ui/button'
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
import { ExternalLink } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { ContentEditor } from '../_components/content-editor'
import { DateTimeField } from '../_components/datetime-field'
import { deleteKbArticleAction, saveKbArticleAction } from '../content-actions'
import { categoryOptions, slugify } from './kb-utils'

function Field({
  id,
  label,
  error,
  hint,
  children,
}: {
  id?: string
  label: string
  error?: string
  hint?: string
  children: React.ReactNode
}) {
  return (
    <div className="grid content-start gap-2">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {error ? (
        <p className="text-sm text-destructive">{error}</p>
      ) : hint ? (
        <p className="text-xs text-muted-foreground">{hint}</p>
      ) : null}
    </div>
  )
}

export function ArticleEditor({
  article,
  categories,
  canSave,
  canDelete,
}: {
  article: AdminKbArticle | null
  categories: AdminKbCategory[]
  canSave: boolean
  canDelete?: boolean
}) {
  const t = useTranslations('admin.knowledgebase')
  const tContent = useTranslations('admin.content')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [values, setValues] = useState({
    title: article?.title ?? '',
    slug: article?.slug ?? '',
    category_id: article?.category?.id
      ? String(article.category.id)
      : categories[0]
        ? String(categories[0].id)
        : '',
    summary: article?.summary ?? '',
    content: article?.content ?? '',
    is_active: article?.is_active ?? true,
    sort_order: article?.sort_order?.toString() ?? '0',
    published_at: article?.published_at ?? null,
  })
  const [slugTouched, setSlugTouched] = useState(!!article)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty(values)
  const [saving, start] = useTransition()

  const set = <K extends keyof typeof values>(
    key: K,
    value: (typeof values)[K]
  ) => setValues((current) => ({ ...current, [key]: value }))

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveKbArticleAction(article?.id ?? null, {
        ...values,
        title: values.title.trim(),
        slug: values.slug.trim(),
        category_id: values.category_id ? Number(values.category_id) : null,
        sort_order: values.sort_order === '' ? null : Number(values.sort_order),
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        toast.error(result.error ?? tContent('fixErrors'))
        return
      }
      setErrors({})
      markSaved()
      toast.success(result.message)
      if (article) router.refresh()
      else router.push(`/admin/knowledgebase/${result.data.id}`)
    })
  }

  return (
    <form
      onSubmit={save}
      className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]"
    >
      <fieldset
        disabled={!canSave}
        className="grid min-w-0 content-start gap-5"
      >
        <Field id="title" label={t('articleTitle')} error={errors.title}>
          <Input
            id="title"
            value={values.title}
            onChange={(event) => {
              set('title', event.target.value)
              if (!slugTouched) set('slug', slugify(event.target.value))
            }}
            className="h-11 text-base"
            required
          />
        </Field>
        <Field
          id="summary"
          label={t('summary')}
          hint={t('summaryHint')}
          error={errors.summary}
        >
          <Input
            id="summary"
            value={values.summary}
            maxLength={255}
            onChange={(event) => set('summary', event.target.value)}
            className="h-11"
          />
        </Field>
        <Field
          id="content"
          label={tContent('body')}
          hint={tContent('bodyHint')}
          error={errors.content}
        >
          <ContentEditor
            id="content"
            value={values.content}
            onChange={(value) => set('content', value)}
            invalid={!!errors.content}
          />
        </Field>
      </fieldset>

      <aside className="grid content-start gap-5">
        <fieldset
          disabled={!canSave}
          className="grid gap-5 rounded-2xl border border-border/60 bg-card/60 p-5"
        >
          <label className="flex items-center justify-between gap-4 text-sm">
            <span>
              <span className="block font-medium">{tContent('visible')}</span>
              <span className="text-xs text-muted-foreground">
                {tContent('visibleHint')}
              </span>
            </span>
            <Switch
              checked={values.is_active}
              onCheckedChange={(on) => set('is_active', on)}
            />
          </label>
          <Field
            id="published_at"
            label={tContent('publishAt')}
            hint={t('publishHint')}
            error={errors.published_at}
          >
            <DateTimeField
              id="published_at"
              value={values.published_at}
              onChange={(value) => set('published_at', value)}
            />
          </Field>
          <Field
            id="category_id"
            label={t('category')}
            error={errors.category_id}
          >
            <Select
              value={values.category_id}
              onValueChange={(value) => set('category_id', value)}
            >
              <SelectTrigger id="category_id" className="h-11 w-full">
                <SelectValue placeholder={t('pickCategory')} />
              </SelectTrigger>
              <SelectContent>
                {categoryOptions(categories).map(({ category, label }) => (
                  <SelectItem key={category.id} value={String(category.id)}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field id="slug" label={tContent('slug')} error={errors.slug}>
            <Input
              id="slug"
              value={values.slug}
              onChange={(event) => {
                set('slug', slugify(event.target.value) || event.target.value)
                setSlugTouched(true)
              }}
              className="h-11 font-mono text-sm"
              required
            />
          </Field>
          <Field
            id="sort_order"
            label={tContent('order')}
            hint={tContent('orderHint')}
            error={errors.sort_order}
          >
            <Input
              id="sort_order"
              type="number"
              min={0}
              value={values.sort_order}
              onChange={(event) => set('sort_order', event.target.value)}
              className="h-11"
            />
          </Field>
        </fieldset>

        {article && (
          <div className="grid gap-2 rounded-2xl border border-border/60 bg-card/60 p-5 text-sm">
            <p className="text-muted-foreground">
              {t('viewCount', { count: article.view_count })}
            </p>
            <a
              href={`/help/articles/${article.slug}`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 text-primary hover:underline"
            >
              <ExternalLink className="size-3.5" />
              {tContent('viewLive')}
            </a>
          </div>
        )}

        {canSave ? (
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={saving || (!!article && !dirty)}
          >
            {saving && <Spinner />}
            {article ? tCommon('save') : t('createArticle')}
          </Button>
        ) : (
          <p className="text-sm text-muted-foreground">
            {tCommon('noPermission')}
          </p>
        )}
        {article && canDelete && (
          <DeleteButton
            action={deleteKbArticleAction.bind(null, article.id)}
            title={tContent('deleteTitle', { name: article.title })}
            description={tContent('deleteConfirm')}
            redirectTo="/admin/knowledgebase"
          />
        )}
      </aside>
    </form>
  )
}
