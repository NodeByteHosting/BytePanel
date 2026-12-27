'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { PermissionGroup } from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { ShieldAlert } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { PermissionPicker } from '../_components/permission-picker'
import { saveRoleAction } from '../config-actions'

export function RoleForm({
  id,
  name: initialName,
  permissions: initialPermissions,
  catalog,
  actorPermissions,
  readOnly,
}: {
  id: number | null
  name: string
  permissions: string[]
  catalog: PermissionGroup[]
  actorPermissions: string[]
  readOnly: boolean
}) {
  const t = useTranslations('admin.roles')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [name, setName] = useState(initialName)
  const [selected, setSelected] = useState(() => new Set(initialPermissions))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({ name, selected })
  const [saving, startSaving] = useTransition()

  const superActor = actorPermissions.includes('*')
  const grantable = (key: string) =>
    superActor || actorPermissions.includes(key)
  const all = selected.has('*')

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    startSaving(async () => {
      const result = await saveRoleAction(id, {
        name: name.trim(),
        permissions: all ? ['*'] : [...selected],
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        toast.error(result.error ?? t('fixErrors'))
        return
      }
      setErrors({})
      markSaved()
      toast.success(result.message)
      if (!id) router.push(`/admin/roles/${result.id}`)
      else router.refresh()
    })
  }

  return (
    <form onSubmit={save} className="grid gap-6">
      <fieldset disabled={readOnly} className="grid gap-6">
        <div className="grid gap-5 sm:grid-cols-2">
          <div className="grid gap-2">
            <Label htmlFor="role-name">{t('name')}</Label>
            <Input
              id="role-name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              className="h-11"
              required
              maxLength={255}
              aria-invalid={errors.name ? true : undefined}
            />
            {errors.name && (
              <p className="text-sm text-destructive">{errors.name}</p>
            )}
          </div>
          <div
            className={cn(
              'flex items-start justify-between gap-4 rounded-xl border px-4 py-3',
              all ? 'border-amber-500/50 bg-amber-500/5' : 'border-border/60'
            )}
          >
            <div className="space-y-1">
              <Label htmlFor="role-all" className="flex items-center gap-1.5">
                <ShieldAlert className="size-4 text-amber-500" />
                {t('allPermissions')}
              </Label>
              <p className="text-xs text-muted-foreground">{t('allHint')}</p>
            </div>
            <Switch
              id="role-all"
              checked={all}
              disabled={!superActor}
              onCheckedChange={(on) =>
                setSelected((current) => {
                  const next = new Set(current)
                  if (on) next.add('*')
                  else next.delete('*')
                  return next
                })
              }
            />
          </div>
        </div>

        <PermissionPicker
          catalog={catalog}
          selected={selected}
          onChange={setSelected}
          grantable={grantable}
          everything={all}
          error={errors.permissions}
          notice={
            !superActor && (
              <p className="text-xs text-muted-foreground">
                {t('limitedHint')}
              </p>
            )
          }
        />
      </fieldset>

      {!readOnly && (
        <Button
          type="submit"
          className="h-11 rounded-full sm:justify-self-end sm:px-8"
          disabled={saving || (!!id && !dirty)}
        >
          {saving && <Spinner />}
          {id ? tCommon('save') : t('create')}
        </Button>
      )}
    </form>
  )
}
