'use client'

import { useState, useTransition } from 'react'

import type { StorageKey, StorageKeyAccess } from '@/packages/core/types/api'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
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
import { Eye, EyeOff, KeyRound, Pencil, Plus, Trash2 } from 'lucide-react'
import { useFormatter, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { deleteKeyAction, updateKeyAction } from './actions'
import { ConfirmDialog } from './file-dialogs'
import { useStorage } from './storage-context'

function KeyRow({ entry }: { entry: StorageKey }) {
  const t = useTranslations('storage.keys')
  const format = useFormatter()
  const { serviceId, capabilities, setOverview } = useStorage()
  const [revealed, setRevealed] = useState(false)
  const [editing, setEditing] = useState(false)
  const [name, setName] = useState(entry.name)
  const [confirming, setConfirming] = useState(false)
  const [pending, start] = useTransition()

  const replace = (change: Partial<StorageKey> | null) =>
    setOverview((current) => ({
      ...current,
      keys: change
        ? current.keys.map((key) =>
            key.accessKey === entry.accessKey ? { ...key, ...change } : key
          )
        : current.keys.filter((key) => key.accessKey !== entry.accessKey),
    }))

  const update = (payload: { name?: string; enabled?: boolean }) =>
    start(async () => {
      const result = await updateKeyAction(serviceId, entry.accessKey, payload)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      replace(payload)
      setEditing(false)
    })

  const remove = () =>
    start(async () => {
      const result = await deleteKeyAction(serviceId, entry.accessKey)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('deleted'))
      setConfirming(false)
      replace(null)
    })

  return (
    <li
      className={cn(
        'grid gap-3 p-4',
        (!entry.enabled || entry.expired) && 'opacity-70'
      )}
    >
      <div className="flex flex-wrap items-center gap-2">
        {editing ? (
          <form
            className="flex min-w-0 flex-1 gap-2"
            onSubmit={(event) => {
              event.preventDefault()
              update({ name })
            }}
          >
            <Input
              value={name}
              onChange={(event) => setName(event.target.value)}
              className="h-9"
              maxLength={32}
              autoFocus
            />
            <Button
              type="submit"
              size="sm"
              className="rounded-full"
              disabled={pending}
            >
              {t('save')}
            </Button>
          </form>
        ) : (
          <p className="flex min-w-0 flex-1 items-center gap-2 font-medium">
            <KeyRound className="size-4 shrink-0 text-primary" />
            <span className="truncate">{entry.name || t('unnamed')}</span>
            <button
              type="button"
              onClick={() => setEditing(true)}
              aria-label={t('rename')}
              className="text-muted-foreground hover:text-foreground"
            >
              <Pencil className="size-3.5" />
            </button>
          </p>
        )}
        <div className="flex flex-wrap gap-1.5 text-[11px] font-medium">
          {capabilities.key_scopes && (
            <span className="rounded-full bg-muted px-2 py-0.5 text-muted-foreground">
              {t(`access.${entry.access}`)}
              {entry.prefix && ` · ${entry.prefix}`}
            </span>
          )}
          {entry.expiresAt && (
            <span
              className={cn(
                'rounded-full px-2 py-0.5',
                entry.expired
                  ? 'bg-destructive/10 text-destructive'
                  : 'bg-muted text-muted-foreground'
              )}
            >
              {entry.expired
                ? t('expired')
                : t('expires', {
                    date: format.dateTime(new Date(entry.expiresAt * 1000), {
                      dateStyle: 'medium',
                    }),
                  })}
            </span>
          )}
          {entry.missing && (
            <span className="rounded-full bg-amber-500/10 px-2 py-0.5 text-amber-600 dark:text-amber-400">
              {t('missing')}
            </span>
          )}
        </div>
        {capabilities.key_toggle && (
          <Switch
            checked={entry.enabled}
            disabled={pending}
            onCheckedChange={(enabled) => update({ enabled })}
            aria-label={t('enabled')}
          />
        )}
        <Button
          variant="ghost"
          size="icon"
          className="size-8 text-destructive"
          aria-label={t('delete')}
          onClick={() => setConfirming(true)}
        >
          <Trash2 className="size-4" />
        </Button>
      </div>
      <dl className="grid gap-1.5 text-sm sm:grid-cols-2">
        <div className="flex min-w-0 items-center gap-2 rounded-lg bg-muted/40 py-0.5 pl-3 pr-0.5">
          <dt className="w-14 shrink-0 text-xs text-muted-foreground">
            {t('accessKey')}
          </dt>
          <dd className="min-w-0 flex-1 truncate font-mono text-xs">
            {entry.accessKey}
          </dd>
          <CopyButton value={entry.accessKey} />
        </div>
        <div className="flex min-w-0 items-center gap-2 rounded-lg bg-muted/40 py-0.5 pl-3 pr-0.5">
          <dt className="w-14 shrink-0 text-xs text-muted-foreground">
            {t('secretKey')}
          </dt>
          <dd className="min-w-0 flex-1 truncate font-mono text-xs">
            {revealed ? entry.secretKey : '•'.repeat(24)}
          </dd>
          <Button
            variant="ghost"
            size="icon"
            className="size-8 shrink-0"
            aria-label={revealed ? t('hide') : t('reveal')}
            onClick={() => setRevealed(!revealed)}
          >
            {revealed ? (
              <EyeOff className="size-4" />
            ) : (
              <Eye className="size-4" />
            )}
          </Button>
          <CopyButton value={entry.secretKey} />
        </div>
      </dl>
      <ConfirmDialog
        open={confirming}
        title={t('deleteTitle', { name: entry.name || entry.accessKey })}
        description={t('deleteConfirm')}
        confirm={t('delete')}
        busy={pending}
        onClose={() => setConfirming(false)}
        onConfirm={remove}
      />
    </li>
  )
}

export function KeysPanel() {
  const t = useTranslations('storage.keys')
  const { overview, capabilities, call, setOverview } = useStorage()
  const [name, setName] = useState('')
  const [access, setAccess] = useState<StorageKeyAccess>('full')
  const [prefix, setPrefix] = useState('')
  const [expires, setExpires] = useState('0')
  const [pending, start] = useTransition()

  const atLimit =
    overview.max_keys > 0 && overview.keys.length >= overview.max_keys

  const create = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await call<{ key: StorageKey }>('keyCreate', {
        name: name.trim(),
        access,
        prefix: prefix.trim(),
        expiresDays: Number(expires),
      })
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('created'))
      setName('')
      setPrefix('')
      setOverview((current) => ({
        ...current,
        keys: [...current.keys, result.data.key],
      }))
    })
  }

  return (
    <div className="grid gap-4">
      <form
        onSubmit={create}
        className="grid gap-4 rounded-xl border border-border/60 bg-card/60 p-4"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-semibold">{t('newKey')}</h3>
          <span className="text-xs text-muted-foreground">
            {overview.max_keys > 0
              ? t('usedOf', {
                  count: overview.keys.length,
                  max: overview.max_keys,
                })
              : t('unlimited')}
          </span>
        </div>
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div className="grid gap-2">
            <Label htmlFor="key-name">{t('name')}</Label>
            <Input
              id="key-name"
              value={name}
              maxLength={32}
              placeholder="backups"
              onChange={(event) => setName(event.target.value)}
              className="h-10"
            />
          </div>
          {capabilities.key_scopes && (
            <>
              <div className="grid gap-2">
                <Label htmlFor="key-access">{t('accessLevel')}</Label>
                <Select
                  value={access}
                  onValueChange={(value) =>
                    setAccess(value as StorageKeyAccess)
                  }
                >
                  <SelectTrigger id="key-access" className="h-10 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {overview.limits.key_access.map((level) => (
                      <SelectItem key={level} value={level}>
                        {t(`access.${level}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="grid gap-2">
                <Label htmlFor="key-prefix">{t('folder')}</Label>
                <Input
                  id="key-prefix"
                  value={prefix}
                  placeholder={t('wholeBucket')}
                  onChange={(event) => setPrefix(event.target.value)}
                  className="h-10 font-mono text-sm"
                />
              </div>
            </>
          )}
          {capabilities.key_expiry && (
            <div className="grid gap-2">
              <Label htmlFor="key-expires">{t('expiry')}</Label>
              <Select value={expires} onValueChange={setExpires}>
                <SelectTrigger id="key-expires" className="h-10 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {overview.limits.key_expiry_days.map((days) => (
                    <SelectItem key={days} value={String(days)}>
                      {days === 0 ? t('never') : t('days', { count: days })}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}
        </div>
        <Button
          type="submit"
          className="justify-self-start rounded-full"
          disabled={pending || atLimit}
        >
          {pending ? <Spinner /> : <Plus className="size-4" />}
          {atLimit ? t('limitReached') : t('create')}
        </Button>
      </form>

      {overview.keys.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border/80 px-6 py-10 text-center text-sm text-muted-foreground">
          {t('empty')}
        </p>
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {overview.keys.map((entry) => (
            <KeyRow key={entry.accessKey} entry={entry} />
          ))}
        </ul>
      )}
    </div>
  )
}
