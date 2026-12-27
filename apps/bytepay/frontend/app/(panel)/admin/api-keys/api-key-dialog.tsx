'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { AdminApiKey, PermissionGroup } from '@/packages/core/types/admin'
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
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Pencil, Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { PermissionPicker } from '../_components/permission-picker'
import { SecretDialog } from '../_components/secret-dialog'
import { saveApiKeyAction } from '../system-actions'

const splitList = (value: string) =>
  value
    .split(/[\s,]+/)
    .map((entry) => entry.trim())
    .filter(Boolean)

export function ApiKeyDialog({
  apiKey,
  catalog,
  canSave,
}: {
  apiKey: AdminApiKey | null
  catalog: PermissionGroup[]
  canSave: boolean
}) {
  const t = useTranslations('admin.apiKeys')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState(apiKey?.name ?? '')
  const [ips, setIps] = useState(apiKey?.ip_addresses.join(', ') ?? '')
  const [enabled, setEnabled] = useState(apiKey?.enabled ?? true)
  const [selected, setSelected] = useState(
    () => new Set(apiKey?.permissions ?? [])
  )
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({ name, ips, enabled, selected })
  const [token, setToken] = useState<string | null>(null)
  const [pending, start] = useTransition()

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveApiKeyAction(apiKey?.id ?? null, {
        name: name.trim(),
        ip_addresses: splitList(ips),
        permissions: [...selected],
        enabled,
      })
      if (!result.ok) {
        const mapped: Record<string, string> = {}
        for (const [key, message] of Object.entries(result.fieldErrors))
          mapped[key.replace(/\.\d+$/, '')] = message
        setErrors(mapped)
        if (result.error) toast.error(result.error)
        return
      }
      setErrors({})
      setOpen(false)
      if (result.data.token) {
        setToken(result.data.token)
        setName('')
        setIps('')
        setSelected(new Set())
      } else {
        toast.success(result.message)
      }
      markSaved()
      router.refresh()
    })
  }

  return (
    <>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger asChild>
          {apiKey ? (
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
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-5xl">
          <DialogHeader>
            <DialogTitle>
              {apiKey ? t('editTitle', { name: apiKey.name }) : t('new')}
            </DialogTitle>
            <DialogDescription>{t('dialogHint')}</DialogDescription>
          </DialogHeader>
          <form onSubmit={save} className="grid gap-5">
            <fieldset disabled={!canSave} className="grid gap-5">
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid content-start gap-2">
                  <Label htmlFor="api-key-name">{t('name')}</Label>
                  <Input
                    id="api-key-name"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    className="h-11"
                    maxLength={255}
                    required
                  />
                  {errors.name && (
                    <p className="text-sm text-destructive">{errors.name}</p>
                  )}
                </div>
                <div className="grid content-start gap-2">
                  <Label htmlFor="api-key-ips">{t('ips')}</Label>
                  <Input
                    id="api-key-ips"
                    value={ips}
                    onChange={(event) => setIps(event.target.value)}
                    placeholder="203.0.113.10, 2001:db8::1"
                    className="h-11 font-mono text-sm"
                  />
                  {errors.ip_addresses ? (
                    <p className="text-sm text-destructive">
                      {errors.ip_addresses}
                    </p>
                  ) : (
                    <p className="text-xs text-muted-foreground">
                      {t('ipsHint')}
                    </p>
                  )}
                </div>
              </div>
              {apiKey && (
                <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
                  <span>
                    <span className="block font-medium">{t('enabled')}</span>
                    <span className="text-xs text-muted-foreground">
                      {t('enabledHint')}
                    </span>
                  </span>
                  <Switch checked={enabled} onCheckedChange={setEnabled} />
                </label>
              )}
              <PermissionPicker
                catalog={catalog}
                selected={selected}
                onChange={setSelected}
                error={errors.permissions}
              />
            </fieldset>
            {canSave && (
              <Button
                type="submit"
                className="h-11 rounded-full sm:justify-self-end sm:px-8"
                disabled={pending || (!!apiKey && !dirty)}
              >
                {pending && <Spinner />}
                {apiKey ? tCommon('save') : t('create')}
              </Button>
            )}
          </form>
        </DialogContent>
      </Dialog>
      <SecretDialog
        secret={token}
        title={t('createdTitle')}
        label={t('token')}
        onClose={() => setToken(null)}
      />
    </>
  )
}
