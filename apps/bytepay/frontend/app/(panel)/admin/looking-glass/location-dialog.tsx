'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { AdminLookingGlassLocation } from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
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
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { saveLookingGlassAction } from '../system-actions'

const SERVICES = ['game', 'vps', 'web'] as const

function initial(location: AdminLookingGlassLocation | null) {
  return {
    name: location?.name ?? '',
    country_code: location?.country_code ?? '',
    city: location?.city ?? '',
    services: location?.services ?? [],
    test_host: location?.test_host ?? '',
    ipv4: location?.ipv4 ?? '',
    ipv6: location?.ipv6 ?? '',
    ping_url: location?.ping_url ?? '',
    test_files: location?.test_files ?? [],
    enabled: location?.enabled ?? false,
    sort: location?.sort?.toString() ?? '0',
  }
}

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

export function LocationDialog({
  location,
}: {
  location: AdminLookingGlassLocation | null
}) {
  const t = useTranslations('admin.lookingGlass')
  const tPublic = useTranslations('lookingGlass')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [values, setValues] = useState(() => initial(location))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty(values)
  const [pending, start] = useTransition()

  const set = <K extends keyof typeof values>(
    key: K,
    value: (typeof values)[K]
  ) => setValues((current) => ({ ...current, [key]: value }))

  const setFile = (index: number, key: 'label' | 'url', value: string) =>
    set(
      'test_files',
      values.test_files.map((file, position) =>
        position === index ? { ...file, [key]: value } : file
      )
    )

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveLookingGlassAction(location?.id ?? null, {
        ...values,
        name: values.name.trim(),
        sort: values.sort === '' ? null : Number(values.sort),
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      setErrors({})
      markSaved()
      toast.success(result.message)
      setOpen(false)
      if (!location) setValues(initial(null))
      router.refresh()
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {location ? (
          <Button
            variant="ghost"
            size="icon"
            className="size-8 rounded-full text-muted-foreground"
            aria-label={tCommon('edit')}
          >
            <Pencil className="size-4" />
          </Button>
        ) : (
          <Button variant="outline" className="rounded-full">
            <Plus className="size-4" />
            {t('add')}
          </Button>
        )}
      </DialogTrigger>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {location ? t('editTitle', { name: location.name }) : t('add')}
          </DialogTitle>
          <DialogDescription>{t('dialogHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="grid gap-5">
          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_5rem_minmax(0,1fr)]">
            <Field id="lg-name" label={t('name')} error={errors.name}>
              <Input
                id="lg-name"
                value={values.name}
                onChange={(event) => set('name', event.target.value)}
                className="h-11"
                required
              />
            </Field>
            <Field
              id="lg-country"
              label={t('country')}
              error={errors.country_code}
            >
              <Input
                id="lg-country"
                value={values.country_code}
                maxLength={2}
                placeholder="GB"
                onChange={(event) =>
                  set('country_code', event.target.value.toUpperCase())
                }
                className="h-11 font-mono uppercase"
              />
            </Field>
            <Field id="lg-city" label={t('city')} error={errors.city}>
              <Input
                id="lg-city"
                value={values.city}
                onChange={(event) => set('city', event.target.value)}
                className="h-11"
              />
            </Field>
          </div>

          <Field label={t('services')} error={errors.services}>
            <div className="flex flex-wrap gap-2">
              {SERVICES.map((service) => {
                const on = values.services.includes(service)
                return (
                  <label
                    key={service}
                    className="flex cursor-pointer items-center gap-2 rounded-full border border-border/60 px-3 py-1.5 text-sm has-[[data-state=checked]]:border-primary has-[[data-state=checked]]:bg-primary/10"
                  >
                    <Checkbox
                      checked={on}
                      onCheckedChange={(checked) =>
                        set(
                          'services',
                          checked
                            ? [...values.services, service]
                            : values.services.filter(
                                (entry) => entry !== service
                              )
                        )
                      }
                    />
                    {tPublic(`services.${service}`)}
                  </label>
                )
              })}
            </div>
          </Field>

          <Field
            id="lg-ping"
            label={t('pingUrl')}
            hint={t('pingUrlHint')}
            error={errors.ping_url}
          >
            <Input
              id="lg-ping"
              value={values.ping_url}
              placeholder="https://lg-lon.nodebyte.host/ping"
              onChange={(event) => set('ping_url', event.target.value)}
              className="h-11 font-mono text-sm"
            />
          </Field>

          <div className="grid gap-4 sm:grid-cols-3">
            <Field id="lg-host" label={t('host')} error={errors.test_host}>
              <Input
                id="lg-host"
                value={values.test_host}
                onChange={(event) => set('test_host', event.target.value)}
                className="h-11 font-mono text-sm"
              />
            </Field>
            <Field id="lg-ipv4" label="IPv4" error={errors.ipv4}>
              <Input
                id="lg-ipv4"
                value={values.ipv4}
                onChange={(event) => set('ipv4', event.target.value)}
                className="h-11 font-mono text-sm"
              />
            </Field>
            <Field id="lg-ipv6" label="IPv6" error={errors.ipv6}>
              <Input
                id="lg-ipv6"
                value={values.ipv6}
                onChange={(event) => set('ipv6', event.target.value)}
                className="h-11 font-mono text-sm"
              />
            </Field>
          </div>

          <Field label={t('testFiles')} hint={t('testFilesHint')}>
            <div className="grid gap-2">
              {values.test_files.map((file, index) => (
                <div key={index} className="grid gap-1">
                  <div className="flex gap-2">
                    <Input
                      value={file.label}
                      placeholder="100 MB"
                      aria-label={t('fileLabel')}
                      onChange={(event) =>
                        setFile(index, 'label', event.target.value)
                      }
                      className="h-10 w-28 shrink-0"
                    />
                    <Input
                      value={file.url}
                      placeholder="https://lg-lon.nodebyte.host/100MB.bin"
                      aria-label={t('fileUrl')}
                      onChange={(event) =>
                        setFile(index, 'url', event.target.value)
                      }
                      className="h-10 min-w-0 flex-1 font-mono text-xs"
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="size-10 shrink-0 text-muted-foreground"
                      aria-label={tCommon('delete')}
                      onClick={() =>
                        set(
                          'test_files',
                          values.test_files.filter(
                            (_, position) => position !== index
                          )
                        )
                      }
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </div>
                  {(errors[`test_files.${index}.label`] ||
                    errors[`test_files.${index}.url`]) && (
                    <p className="text-sm text-destructive">
                      {errors[`test_files.${index}.label`] ??
                        errors[`test_files.${index}.url`]}
                    </p>
                  )}
                </div>
              ))}
              {values.test_files.length < 6 && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="justify-self-start rounded-full"
                  onClick={() =>
                    set('test_files', [
                      ...values.test_files,
                      { label: '', url: '' },
                    ])
                  }
                >
                  <Plus className="size-3.5" />
                  {t('addFile')}
                </Button>
              )}
            </div>
          </Field>

          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_6rem]">
            <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
              <span>
                <span className="block font-medium">{t('public')}</span>
                <span className="text-xs text-muted-foreground">
                  {t('publicHint')}
                </span>
              </span>
              <Switch
                checked={values.enabled}
                onCheckedChange={(on) => set('enabled', on)}
              />
            </label>
            <Field id="lg-sort" label={t('order')} error={errors.sort}>
              <Input
                id="lg-sort"
                type="number"
                min={0}
                value={values.sort}
                onChange={(event) => set('sort', event.target.value)}
                className="h-11"
              />
            </Field>
          </div>

          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending || (!!location && !dirty)}
          >
            {pending && <Spinner />}
            {location ? tCommon('save') : t('create')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
