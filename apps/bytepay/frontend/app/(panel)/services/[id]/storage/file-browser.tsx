'use client'

import { useCallback, useEffect, useRef, useState, useTransition } from 'react'

import type {
  StorageDeletedFile,
  StorageFile,
  StorageFolder,
  StorageListing,
} from '@/packages/core/types/api'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/packages/ui/components/ui/dropdown-menu'
import { Input } from '@/packages/ui/components/ui/input'
import { Skeleton } from '@/packages/ui/components/ui/skeleton'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import {
  ChevronRight,
  Download,
  File as FileIcon,
  Folder,
  FolderPlus,
  FolderUp,
  HardDrive,
  History,
  MoreHorizontal,
  Pencil,
  RefreshCw,
  Search,
  Share2,
  Trash2,
  Undo2,
  Upload,
} from 'lucide-react'
import { useFormatter, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import {
  ConfirmDialog,
  HistoryDialog,
  MoveDialog,
  NewFolderDialog,
  ShareDialog,
} from './file-dialogs'
import { formatBytes, joinKey, useStorage } from './storage-context'
import { UploadPanel } from './upload-panel'
import { useUploadQueue } from './upload-queue'

type Selection = { keys: string[]; folders: string[] }

type Modal =
  | { type: 'folder' }
  | { type: 'share'; file: StorageFile }
  | { type: 'move'; from: string; folder: boolean }
  | { type: 'history'; file: StorageFile }
  | { type: 'delete'; selection: Selection }
  | null

async function readEntries(
  entry: FileSystemEntry,
  path: string,
  out: { file: File; path: string }[]
) {
  if (entry.isFile) {
    const file = await new Promise<File>((resolve, reject) =>
      (entry as FileSystemFileEntry).file(resolve, reject)
    )
    out.push({ file, path: path + file.name })
    return
  }
  const reader = (entry as FileSystemDirectoryEntry).createReader()
  let batch: FileSystemEntry[]
  do {
    batch = await new Promise<FileSystemEntry[]>((resolve, reject) =>
      reader.readEntries(resolve, reject)
    )
    for (const child of batch)
      await readEntries(child, `${path}${entry.name}/`, out)
  } while (batch.length)
}

export function FileBrowser() {
  const t = useTranslations('storage.files')
  const format = useFormatter()
  const { serviceId, overview, capabilities, call, setOverview } = useStorage()
  const [prefix, setPrefix] = useState('')
  const [folders, setFolders] = useState<StorageFolder[]>([])
  const [files, setFiles] = useState<StorageFile[]>([])
  const [nextToken, setNextToken] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [modal, setModal] = useState<Modal>(null)
  const [dragging, setDragging] = useState(false)
  const [showDeleted, setShowDeleted] = useState(false)
  const [deleted, setDeleted] = useState<StorageDeletedFile[]>([])
  const [busy, start] = useTransition()
  const fileInput = useRef<HTMLInputElement>(null)
  const folderInput = useRef<HTMLInputElement>(null)
  const dragDepth = useRef(0)
  const zipForm = useRef<HTMLFormElement>(null)
  const [zipSelection, setZipSelection] = useState<Selection>({
    keys: [],
    folders: [],
  })

  const versioning =
    capabilities.versioning && overview.settings.versioning === 'Enabled'

  const load = useCallback(
    async (target: string, more?: string | null) => {
      setLoading(true)
      const result = await call<StorageListing>('files', {
        prefix: target,
        token: more ?? undefined,
      })
      setLoading(false)
      if (!result.ok) {
        setError(result.error)
        return
      }
      setError(null)
      setFolders((current) =>
        more ? [...current, ...result.data.folders] : result.data.folders
      )
      setFiles((current) =>
        more ? [...current, ...result.data.files] : result.data.files
      )
      setNextToken(result.data.nextToken)
    },
    [call]
  )

  const loadDeleted = useCallback(
    async (target: string) => {
      const result = await call<{ files: StorageDeletedFile[] }>('deleted', {
        prefix: target,
      })
      if (result.ok) setDeleted(result.data.files)
      else toast.error(result.error)
    },
    [call]
  )

  const refreshUsage = useCallback(async () => {
    const result = await call<{ data: typeof overview }>('overview')
    if (result.ok)
      setOverview((current) => ({
        ...current,
        used_bytes: result.data.data.used_bytes,
      }))
  }, [call, setOverview])

  const { uploads, enqueue, cancel, clearFinished } = useUploadQueue({
    serviceId,
    partSize: overview.limits.part_size,
    onFinished: () => {
      void load(prefix)
      void refreshUsage()
    },
  })

  useEffect(() => {
    let active = true
    void (async () => {
      await Promise.resolve()
      if (active) await load(prefix)
    })()
    return () => {
      active = false
    }
  }, [load, prefix])

  const open = (target: string) => {
    setSelected(new Set())
    setSearch('')
    setShowDeleted(false)
    setPrefix(target)
  }

  const needle = search.trim().toLowerCase()
  const shownFolders = folders.filter((folder) =>
    folder.name.toLowerCase().includes(needle)
  )
  const shownFiles = files.filter((file) =>
    file.name.toLowerCase().includes(needle)
  )
  const allIds = [
    ...shownFolders.map((folder) => `d:${folder.prefix}`),
    ...shownFiles.map((file) => `f:${file.key}`),
  ]
  const allSelected =
    allIds.length > 0 && allIds.every((id) => selected.has(id))

  const toggle = (id: string, on: boolean) =>
    setSelected((current) => {
      const next = new Set(current)
      if (on) next.add(id)
      else next.delete(id)
      return next
    })

  const selection = (ids: Iterable<string>): Selection => {
    const keys: string[] = []
    const folderList: string[] = []
    for (const id of ids) {
      if (id.startsWith('f:')) keys.push(id.slice(2))
      else folderList.push(id.slice(2))
    }
    return { keys, folders: folderList }
  }

  const enqueueFiles = (items: { file: File; path: string }[]) => {
    if (!items.length) return
    enqueue(
      items.map(({ file, path }) => ({ file, key: joinKey(prefix, path) }))
    )
  }

  const onDrop = async (event: React.DragEvent) => {
    event.preventDefault()
    dragDepth.current = 0
    setDragging(false)
    const entries = Array.from(event.dataTransfer.items)
      .map((item) => item.webkitGetAsEntry?.())
      .filter((entry): entry is FileSystemEntry => !!entry)
    if (entries.length) {
      const out: { file: File; path: string }[] = []
      for (const entry of entries) await readEntries(entry, '', out)
      enqueueFiles(out)
    } else {
      enqueueFiles(
        Array.from(event.dataTransfer.files).map((file) => ({
          file,
          path: file.name,
        }))
      )
    }
  }

  const pick = (event: React.ChangeEvent<HTMLInputElement>) => {
    enqueueFiles(
      Array.from(event.target.files ?? []).map((file) => ({
        file,
        path: file.webkitRelativePath || file.name,
      }))
    )
    event.target.value = ''
  }

  const download = (target: Selection) =>
    start(async () => {
      if (target.keys.length === 1 && !target.folders.length) {
        const result = await call<{ url: string }>('downloadLink', {
          key: target.keys[0],
        })
        if (result.ok) window.location.assign(result.data.url)
        else toast.error(result.error)
        return
      }
      const check = await call('zipCheck', {
        base: prefix,
        keys: target.keys,
        folders: target.folders,
        check: 1,
      })
      if (!check.ok) {
        toast.error(check.error)
        return
      }
      setZipSelection(target)
      requestAnimationFrame(() => zipForm.current?.submit())
      toast.info(t('zipping'))
    })

  const remove = (target: Selection) =>
    start(async () => {
      const result = await call('delete', target)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(
        t('deleted', { count: target.keys.length + target.folders.length })
      )
      setSelected(new Set())
      setModal(null)
      await load(prefix)
      void refreshUsage()
    })

  const undelete = (file: StorageDeletedFile) =>
    start(async () => {
      const result = await call('undelete', {
        key: file.key,
        markerId: file.markerId,
      })
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('restored', { name: file.name }))
      await Promise.all([loadDeleted(prefix), load(prefix)])
    })

  const crumbs = prefix
    .split('/')
    .filter(Boolean)
    .map((part, index, parts) => ({
      name: part,
      prefix: `${parts.slice(0, index + 1).join('/')}/`,
    }))

  const selectedSelection = selection(selected)
  const selectedCount = selected.size

  return (
    <div
      className="relative grid gap-4"
      onDragEnter={(event) => {
        if (!event.dataTransfer.types.includes('Files')) return
        dragDepth.current++
        setDragging(true)
      }}
      onDragOver={(event) => event.preventDefault()}
      onDragLeave={() => {
        dragDepth.current = Math.max(0, dragDepth.current - 1)
        if (dragDepth.current === 0) setDragging(false)
      }}
      onDrop={onDrop}
    >
      {dragging && (
        <div className="pointer-events-none absolute inset-0 z-20 flex items-center justify-center rounded-2xl border-2 border-dashed border-primary bg-primary/10 backdrop-blur-sm">
          <p className="flex items-center gap-2 font-medium text-primary">
            <Upload className="size-5" />
            {t('dropHere')}
          </p>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <Button
          className="rounded-full"
          onClick={() => fileInput.current?.click()}
        >
          <Upload className="size-4" />
          {t('upload')}
        </Button>
        <Button
          variant="outline"
          className="rounded-full"
          onClick={() => folderInput.current?.click()}
        >
          <FolderUp className="size-4" />
          <span className="hidden sm:inline">{t('uploadFolder')}</span>
        </Button>
        <Button
          variant="outline"
          className="rounded-full"
          onClick={() => setModal({ type: 'folder' })}
        >
          <FolderPlus className="size-4" />
          <span className="hidden sm:inline">{t('newFolder')}</span>
        </Button>
        <div className="relative min-w-0 flex-1 basis-40">
          <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={t('filter')}
            aria-label={t('filter')}
            className="h-10 pl-9"
          />
        </div>
        <Button
          variant="ghost"
          size="icon"
          className="size-10 rounded-full"
          aria-label={t('refresh')}
          onClick={() => void load(prefix)}
          disabled={loading}
        >
          <RefreshCw className={cn('size-4', loading && 'animate-spin')} />
        </Button>
        <input ref={fileInput} type="file" multiple hidden onChange={pick} />
        <input
          ref={folderInput}
          type="file"
          multiple
          hidden
          onChange={pick}
          {...({ webkitdirectory: '' } as Record<string, string>)}
        />
      </div>

      <nav
        aria-label={t('path')}
        className="flex min-w-0 flex-wrap items-center gap-1 text-sm"
      >
        <button
          type="button"
          onClick={() => open('')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-md px-1.5 py-0.5 hover:bg-muted',
            !prefix && 'font-semibold'
          )}
        >
          <HardDrive className="size-3.5" />
          {overview.bucket}
        </button>
        {crumbs.map((crumb, index) => (
          <span
            key={crumb.prefix}
            className="inline-flex min-w-0 items-center gap-1"
          >
            <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" />
            <button
              type="button"
              onClick={() => open(crumb.prefix)}
              className={cn(
                'truncate rounded-md px-1.5 py-0.5 hover:bg-muted',
                index === crumbs.length - 1 && 'font-semibold'
              )}
            >
              {crumb.name}
            </button>
          </span>
        ))}
        {versioning && (
          <Button
            variant="ghost"
            size="sm"
            className="ml-auto h-8 rounded-full text-xs"
            onClick={() => {
              const next = !showDeleted
              setShowDeleted(next)
              if (next) void loadDeleted(prefix)
            }}
          >
            <Undo2 className="size-3.5" />
            {showDeleted ? t('hideDeleted') : t('showDeleted')}
          </Button>
        )}
      </nav>

      {selectedCount > 0 && (
        <div className="flex flex-wrap items-center gap-2 rounded-xl border border-primary/30 bg-primary/5 px-3 py-2 text-sm">
          <span className="font-medium">
            {t('selected', { count: selectedCount })}
          </span>
          <div className="ml-auto flex gap-1">
            <Button
              size="sm"
              variant="ghost"
              className="rounded-full"
              disabled={busy}
              onClick={() => download(selectedSelection)}
            >
              <Download className="size-3.5" />
              {t('download')}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              className="rounded-full text-destructive"
              disabled={busy}
              onClick={() =>
                setModal({ type: 'delete', selection: selectedSelection })
              }
            >
              <Trash2 className="size-3.5" />
              {t('delete')}
            </Button>
          </div>
        </div>
      )}

      <div className="overflow-hidden rounded-xl border border-border/60 bg-card/60">
        <div className="flex items-center gap-3 border-b border-border/60 px-3 py-2 text-xs font-medium text-muted-foreground">
          <Checkbox
            checked={allSelected}
            onCheckedChange={(on) =>
              setSelected(on === true ? new Set(allIds) : new Set())
            }
            aria-label={t('selectAll')}
          />
          <span className="flex-1">{t('name')}</span>
          <span className="hidden w-24 text-right sm:block">{t('size')}</span>
          <span className="hidden w-40 text-right md:block">
            {t('modified')}
          </span>
          <span className="w-8" />
        </div>

        {error ? (
          <p className="px-4 py-10 text-center text-sm text-destructive">
            {error}
          </p>
        ) : loading && !folders.length && !files.length ? (
          <div className="grid gap-2 p-3">
            {[0, 1, 2, 3].map((index) => (
              <Skeleton key={index} className="h-9 rounded-lg" />
            ))}
          </div>
        ) : !shownFolders.length && !shownFiles.length ? (
          <div className="flex flex-col items-center gap-2 px-4 py-12 text-center text-sm text-muted-foreground">
            <Upload className="size-6" />
            {needle ? t('noMatches') : t('empty')}
          </div>
        ) : (
          <ul className="divide-y divide-border/60">
            {shownFolders.map((folder) => {
              const id = `d:${folder.prefix}`
              return (
                <li
                  key={id}
                  className="flex items-center gap-3 px-3 py-2 text-sm hover:bg-muted/40"
                >
                  <Checkbox
                    checked={selected.has(id)}
                    onCheckedChange={(on) => toggle(id, on === true)}
                    aria-label={folder.name}
                  />
                  <button
                    type="button"
                    onClick={() => open(folder.prefix)}
                    className="flex min-w-0 flex-1 items-center gap-2 text-left font-medium"
                  >
                    <Folder className="size-4 shrink-0 fill-primary/20 text-primary" />
                    <span className="truncate">{folder.name}</span>
                  </button>
                  <span className="hidden w-24 sm:block" />
                  <span className="hidden w-40 md:block" />
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        className="size-8"
                        aria-label={t('actions')}
                      >
                        <MoreHorizontal className="size-4" />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem
                        onSelect={() =>
                          download({ keys: [], folders: [folder.prefix] })
                        }
                      >
                        <Download className="size-4" />
                        {t('downloadZip')}
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        onSelect={() =>
                          setModal({
                            type: 'move',
                            from: folder.prefix,
                            folder: true,
                          })
                        }
                      >
                        <Pencil className="size-4" />
                        {t('rename')}
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        className="text-destructive"
                        onSelect={() =>
                          setModal({
                            type: 'delete',
                            selection: { keys: [], folders: [folder.prefix] },
                          })
                        }
                      >
                        <Trash2 className="size-4" />
                        {t('delete')}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </li>
              )
            })}
            {shownFiles.map((file) => {
              const id = `f:${file.key}`
              return (
                <li
                  key={id}
                  className="flex items-center gap-3 px-3 py-2 text-sm hover:bg-muted/40"
                >
                  <Checkbox
                    checked={selected.has(id)}
                    onCheckedChange={(on) => toggle(id, on === true)}
                    aria-label={file.name}
                  />
                  <button
                    type="button"
                    onClick={() => download({ keys: [file.key], folders: [] })}
                    className="flex min-w-0 flex-1 items-center gap-2 text-left"
                  >
                    <FileIcon className="size-4 shrink-0 text-muted-foreground" />
                    <span className="truncate">{file.name}</span>
                  </button>
                  <span className="hidden w-24 text-right tabular-nums text-muted-foreground sm:block">
                    {formatBytes(file.size)}
                  </span>
                  <span className="hidden w-40 text-right text-xs text-muted-foreground md:block">
                    {format.dateTime(new Date(file.lastModified), {
                      dateStyle: 'medium',
                      timeStyle: 'short',
                    })}
                  </span>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        className="size-8"
                        aria-label={t('actions')}
                      >
                        <MoreHorizontal className="size-4" />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem
                        onSelect={() =>
                          download({ keys: [file.key], folders: [] })
                        }
                      >
                        <Download className="size-4" />
                        {t('download')}
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        onSelect={() => setModal({ type: 'share', file })}
                      >
                        <Share2 className="size-4" />
                        {t('share')}
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        onSelect={() =>
                          setModal({
                            type: 'move',
                            from: file.key,
                            folder: false,
                          })
                        }
                      >
                        <Pencil className="size-4" />
                        {t('rename')}
                      </DropdownMenuItem>
                      {versioning && (
                        <DropdownMenuItem
                          onSelect={() => setModal({ type: 'history', file })}
                        >
                          <History className="size-4" />
                          {t('history')}
                        </DropdownMenuItem>
                      )}
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        className="text-destructive"
                        onSelect={() =>
                          setModal({
                            type: 'delete',
                            selection: { keys: [file.key], folders: [] },
                          })
                        }
                      >
                        <Trash2 className="size-4" />
                        {t('delete')}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </li>
              )
            })}
          </ul>
        )}

        {nextToken && (
          <div className="border-t border-border/60 p-2 text-center">
            <Button
              variant="ghost"
              size="sm"
              className="rounded-full"
              disabled={loading}
              onClick={() => void load(prefix, nextToken)}
            >
              {loading && <Spinner />}
              {t('loadMore')}
            </Button>
          </div>
        )}
      </div>

      {showDeleted && (
        <section className="grid gap-2 rounded-xl border border-dashed border-border/80 p-3">
          <h3 className="text-sm font-semibold">{t('deletedTitle')}</h3>
          {deleted.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('noDeleted')}</p>
          ) : (
            <ul className="divide-y divide-border/60">
              {deleted.map((file) => (
                <li
                  key={file.key}
                  className="flex items-center gap-3 py-2 text-sm"
                >
                  <FileIcon className="size-4 shrink-0 text-muted-foreground" />
                  <span className="min-w-0 flex-1 truncate">{file.name}</span>
                  <span className="hidden text-xs text-muted-foreground sm:block">
                    {format.dateTime(new Date(file.deletedAt), {
                      dateStyle: 'medium',
                    })}
                  </span>
                  <Button
                    size="sm"
                    variant="outline"
                    className="rounded-full"
                    disabled={busy}
                    onClick={() => undelete(file)}
                  >
                    <Undo2 className="size-3.5" />
                    {t('restore')}
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      <UploadPanel
        uploads={uploads}
        onCancel={cancel}
        onClear={clearFinished}
      />

      <form
        ref={zipForm}
        method="post"
        action={`/services/${serviceId}/storage/zip`}
        hidden
      >
        <input type="hidden" name="base" value={prefix} />
        {zipSelection.keys.map((key) => (
          <input key={`k${key}`} type="hidden" name="keys" value={key} />
        ))}
        {zipSelection.folders.map((folder) => (
          <input
            key={`d${folder}`}
            type="hidden"
            name="folders"
            value={folder}
          />
        ))}
      </form>

      <NewFolderDialog
        open={modal?.type === 'folder'}
        onClose={() => setModal(null)}
        prefix={prefix}
        onCreated={() => void load(prefix)}
      />
      <ShareDialog
        file={modal?.type === 'share' ? modal.file : null}
        onClose={() => setModal(null)}
      />
      <MoveDialog
        target={modal?.type === 'move' ? modal : null}
        onClose={() => setModal(null)}
        onMoved={() => void load(prefix)}
      />
      <HistoryDialog
        file={modal?.type === 'history' ? modal.file : null}
        onClose={() => setModal(null)}
        onChanged={() => void load(prefix)}
      />
      <ConfirmDialog
        open={modal?.type === 'delete'}
        title={t('deleteTitle', {
          count:
            modal?.type === 'delete'
              ? modal.selection.keys.length + modal.selection.folders.length
              : 0,
        })}
        description={versioning ? t('deleteRecoverable') : t('deleteForever')}
        confirm={t('delete')}
        busy={busy}
        onClose={() => setModal(null)}
        onConfirm={() => modal?.type === 'delete' && remove(modal.selection)}
      />
    </div>
  )
}
