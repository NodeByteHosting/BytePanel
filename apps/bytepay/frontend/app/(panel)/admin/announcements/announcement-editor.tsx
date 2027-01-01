'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { AdminAnnouncement } from '@/packages/core/types/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { ExternalLink } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { ContentEditor } from '../_components/content-editor'
import { DateTimeField } from '../_components/datetime-field'
import {
  deleteAnnouncementAction,
  saveAnnouncementAction,
} from '../content-actions'
import { slugify } from '../knowledgebase/kb-utils'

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

export function AnnouncementEditor({
  announcement,
  canSave,
  canDelete,
}: {
  announcement: AdminAnnouncement | null
  canSave: boolean
  canDelete?: boolean
}) {
  const t = useTranslations('admin.announcements')
  const tContent = useTranslations('admin.content')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [values, setValues] = useState({
    title: announcement?.title ?? '',
    slug: announcement?.slug ?? '',
    description: announcement?.description ?? '',
    content: announcement?.content ?? '',
    is_active: announcement?.is_active ?? false,
    published_at: announcement?.published_at ?? null,
  })
  const [slugTouched, setSlugTouched] = useState(!!announcement)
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
      const result = await saveAnnouncementAction(announcement?.id ?? null, {
        ...values,
        title: values.title.trim(),
        slug: values.slug.trim(),
        description: values.description.trim(),
        published_at: values.published_at ?? new Date().toISOString(),
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        toast.error(result.error ?? tContent('fixErrors'))
        return
      }
      setErrors({})
      markSaved()
      toast.success(result.message)
      if (announcement) router.refresh()
      else router.push(`/admin/announcements/${result.data.id}`)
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
        <Field id="title" label={t('announcementTitle')} error={errors.title}>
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
          id="description"
          label={t('description')}
          hint={t('descriptionHint')}
          error={errors.description}
        >
          <Input
            id="description"
            value={values.description}
            maxLength={255}
            onChange={(event) => set('description', event.target.value)}
            className="h-11"
            required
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
                {t('visibleHint')}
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
        </fieldset>

        {announcement && (
          <a
            href={`/announcements/${announcement.slug}`}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 px-1 text-sm text-primary hover:underline"
          >
            <ExternalLink className="size-3.5" />
            {tContent('viewLive')}
          </a>
        )}

        {canSave ? (
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={saving || (!!announcement && !dirty)}
          >
            {saving && <Spinner />}
            {announcement ? tCommon('save') : t('create')}
          </Button>
        ) : (
          <p className="text-sm text-muted-foreground">
            {tCommon('noPermission')}
          </p>
        )}
        {announcement && canDelete && (
          <DeleteButton
            action={deleteAnnouncementAction.bind(null, announcement.id)}
            title={tContent('deleteTitle', { name: announcement.title })}
            description={tContent('deleteConfirm')}
            redirectTo="/admin/announcements"
          />
        )}
      </aside>
    </form>
  )
}
