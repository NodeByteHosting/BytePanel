'use client'

import { useEffect, useState, useTransition } from 'react'

import type { StorageFile, StorageVersion } from '@/packages/core/types/api'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/packages/ui/components/ui/alert-dialog'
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
import { Download, RotateCcw, Trash2 } from 'lucide-react'
import { useFormatter, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { formatBytes, useStorage } from './storage-context'

export function ConfirmDialog({
  open,
  title,
  description,
  confirm,
  busy,
  onClose,
  onConfirm,
}: {
  open: boolean
  title: string
  description: string
  confirm: string
  busy: boolean
  onClose: () => void
  onConfirm: () => void
}) {
  const tCommon = useTranslations('common')
  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
          <AlertDialogAction
            onClick={(event) => {
              event.preventDefault()
              onConfirm()
            }}
            disabled={busy}
            className="bg-destructive text-white hover:bg-destructive/90"
          >
            {busy && <Spinner />}
            {confirm}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

export function NewFolderDialog({
  open,
  prefix,
  onClose,
  onCreated,
}: {
  open: boolean
  prefix: string
  onClose: () => void
  onCreated: () => void
}) {
  const t = useTranslations('storage.files')
  const { call } = useStorage()
  const [name, setName] = useState('')
  const [pending, start] = useTransition()

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await call('folders', {
        path: `${prefix}${name.trim().replace(/^\/+|\/+$/g, '')}`,
      })
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setName('')
      onClose()
      onCreated()
    })
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t('newFolder')}</DialogTitle>
          <DialogDescription>{t('newFolderHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="grid gap-4">
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="backups"
            className="h-11"
            autoFocus
            required
          />
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending || !name.trim()}
          >
            {pending && <Spinner />}
            {t('create')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function ShareDialog({
  file,
  onClose,
}: {
  file: StorageFile | null
  onClose: () => void
}) {
  const t = useTranslations('storage.files')
  const format = useFormatter()
  const { call, overview, capabilities } = useStorage()
  const [expires, setExpires] = useState(
    String(overview.limits.share_expiries[1] ?? 86400)
  )
  const [link, setLink] = useState<{ url: string; expiresAt: string } | null>(
    null
  )
  const [pending, start] = useTransition()

  const create = () =>
    start(async () => {
      if (!file) return
      const result = await call<{ url: string; expiresAt: string }>('share', {
        key: file.key,
        expires: Number(expires),
      })
      if (result.ok) setLink(result.data)
      else toast.error(result.error)
    })

  const close = () => {
    setLink(null)
    onClose()
  }

  return (
    <Dialog open={!!file} onOpenChange={(next) => !next && close()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {t('shareTitle', { name: file?.name ?? '' })}
          </DialogTitle>
          <DialogDescription>
            {capabilities.share_revoke
              ? t('shareHint')
              : t('shareHintNoRevoke')}
          </DialogDescription>
        </DialogHeader>
        {link ? (
          <div className="grid gap-2">
            <div className="flex items-center gap-2 rounded-xl border border-border/60 bg-muted/40 py-1 pl-3 pr-1">
              <code className="min-w-0 flex-1 truncate font-mono text-xs">
                {link.url}
              </code>
              <CopyButton value={link.url} />
            </div>
            <p className="text-xs text-muted-foreground">
              {t('linkExpires', {
                date: format.dateTime(new Date(link.expiresAt), {
                  dateStyle: 'medium',
                  timeStyle: 'short',
                }),
              })}
            </p>
          </div>
        ) : (
          <div className="grid gap-4">
            <div className="grid gap-2">
              <Label htmlFor="share-expires">{t('expiresIn')}</Label>
              <Select value={expires} onValueChange={setExpires}>
                <SelectTrigger id="share-expires" className="h-11 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {overview.limits.share_expiries.map((seconds) => (
                    <SelectItem key={seconds} value={String(seconds)}>
                      {seconds < 86400
                        ? t('hours', { count: seconds / 3600 })
                        : t('days', { count: seconds / 86400 })}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <Button
              className="h-11 rounded-full"
              onClick={create}
              disabled={pending}
            >
              {pending && <Spinner />}
              {t('createLink')}
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

export function MoveDialog({
  target,
  onClose,
  onMoved,
}: {
  target: { from: string; folder: boolean } | null
  onClose: () => void
  onMoved: () => void
}) {
  const t = useTranslations('storage.files')
  const { call } = useStorage()
  const [destination, setDestination] = useState('')
  const [pending, start] = useTransition()
  const [opened, setOpened] = useState<string | null>(null)

  if (target && opened !== target.from) {
    setOpened(target.from)
    setDestination(target.folder ? target.from.replace(/\/$/, '') : target.from)
  }

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!target) return
    start(async () => {
      const result = await call('move', {
        from: target.from,
        to: destination.trim(),
        folder: target.folder,
      })
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('moved'))
      setOpened(null)
      onClose()
      onMoved()
    })
  }

  return (
    <Dialog
      open={!!target}
      onOpenChange={(next) => {
        if (!next) {
          setOpened(null)
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {target?.folder ? t('moveFolder') : t('moveFile')}
          </DialogTitle>
          <DialogDescription>{t('moveHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="grid gap-4">
          <Input
            value={destination}
            onChange={(event) => setDestination(event.target.value)}
            className="h-11 font-mono text-sm"
            autoFocus
            required
          />
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending || !destination.trim()}
          >
            {pending && <Spinner />}
            {t('save')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function HistoryDialog({
  file,
  onClose,
  onChanged,
}: {
  file: StorageFile | null
  onClose: () => void
  onChanged: () => void
}) {
  const t = useTranslations('storage.files')
  const format = useFormatter()
  const { call } = useStorage()
  const [versions, setVersions] = useState<StorageVersion[] | null>(null)
  const [pending, start] = useTransition()
  const key = file?.key ?? null

  useEffect(() => {
    if (!key) return
    let active = true
    void (async () => {
      await Promise.resolve()
      if (!active) return
      setVersions(null)
      const result = await call<{ versions: StorageVersion[] }>('versions', {
        key,
      })
      if (!active) return
      if (result.ok) setVersions(result.data.versions)
      else toast.error(result.error)
    })()
    return () => {
      active = false
    }
  }, [call, key])

  const act = (
    operation: 'versionRestore' | 'versionDelete',
    version: StorageVersion
  ) =>
    start(async () => {
      if (!file) return
      const result = await call(operation, {
        key: file.key,
        versionId: version.versionId,
      })
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(
        operation === 'versionRestore'
          ? t('versionRestored')
          : t('versionDeleted')
      )
      onChanged()
      const refreshed = await call<{ versions: StorageVersion[] }>('versions', {
        key: file.key,
      })
      if (refreshed.ok) setVersions(refreshed.data.versions)
    })

  const downloadVersion = (version: StorageVersion) =>
    start(async () => {
      if (!file) return
      const result = await call<{ url: string }>('downloadLink', {
        key: file.key,
        versionId: version.versionId,
      })
      if (result.ok) window.location.assign(result.data.url)
      else toast.error(result.error)
    })

  return (
    <Dialog open={!!file} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>
            {t('historyTitle', { name: file?.name ?? '' })}
          </DialogTitle>
          <DialogDescription>{t('historyHint')}</DialogDescription>
        </DialogHeader>
        {!versions ? (
          <div className="flex justify-center py-8">
            <Spinner />
          </div>
        ) : (
          <ul className="divide-y divide-border/60 rounded-xl border border-border/60">
            {versions.map((version) => (
              <li
                key={version.versionId}
                className={cn(
                  'flex flex-wrap items-center gap-2 px-3 py-2 text-sm',
                  version.deleteMarker && 'text-muted-foreground'
                )}
              >
                <div className="min-w-0 flex-1">
                  <p className="font-medium">
                    {format.dateTime(new Date(version.lastModified), {
                      dateStyle: 'medium',
                      timeStyle: 'short',
                    })}
                  </p>
                  <p className="text-xs text-muted-foreground">
                    {version.deleteMarker
                      ? t('deletedMarker')
                      : [
                          formatBytes(version.size),
                          version.isLatest && t('current'),
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                  </p>
                </div>
                {!version.deleteMarker && (
                  <div className="flex gap-1">
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-8"
                      aria-label={t('download')}
                      disabled={pending}
                      onClick={() => downloadVersion(version)}
                    >
                      <Download className="size-4" />
                    </Button>
                    {!version.isLatest && (
                      <Button
                        variant="ghost"
                        size="icon"
                        className="size-8"
                        aria-label={t('restore')}
                        disabled={pending}
                        onClick={() => act('versionRestore', version)}
                      >
                        <RotateCcw className="size-4" />
                      </Button>
                    )}
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-8 text-destructive"
                      aria-label={t('delete')}
                      disabled={pending}
                      onClick={() => act('versionDelete', version)}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  )
}
