'use client'

import { Button } from '@/packages/ui/components/ui/button'
import { Progress } from '@/packages/ui/components/ui/progress'
import { CheckCircle2, CircleAlert, Upload, X } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { formatBytes } from './storage-context'
import type { UploadItem } from './upload-queue'

export function UploadPanel({
  uploads,
  onCancel,
  onClear,
}: {
  uploads: UploadItem[]
  onCancel: (id: number) => void
  onClear: () => void
}) {
  const t = useTranslations('storage.uploads')
  if (!uploads.length) return null

  const total = uploads.reduce((sum, item) => sum + item.size, 0)
  const loaded = uploads.reduce((sum, item) => sum + item.loaded, 0)
  const active = uploads.filter(
    (item) => item.status === 'queued' || item.status === 'uploading'
  ).length

  return (
    <section className="grid gap-3 rounded-xl border border-border/60 bg-card/60 p-4">
      <div className="flex items-center gap-3">
        <Upload className="size-4 text-primary" />
        <p className="flex-1 text-sm font-medium">
          {active ? t('uploading', { count: active }) : t('finished')}
        </p>
        <span className="text-xs tabular-nums text-muted-foreground">
          {formatBytes(loaded)} / {formatBytes(total)}
        </span>
        {!active && (
          <Button
            variant="ghost"
            size="sm"
            className="h-7 rounded-full text-xs"
            onClick={onClear}
          >
            {t('clear')}
          </Button>
        )}
      </div>
      <Progress value={total ? (loaded / total) * 100 : 0} />
      <ul className="grid max-h-56 gap-1 overflow-y-auto">
        {uploads.map((item) => (
          <li key={item.id} className="flex items-center gap-2 text-xs">
            {item.status === 'done' ? (
              <CheckCircle2 className="size-3.5 shrink-0 text-emerald-500" />
            ) : item.status === 'failed' ? (
              <CircleAlert className="size-3.5 shrink-0 text-destructive" />
            ) : (
              <span className="w-9 shrink-0 tabular-nums text-muted-foreground">
                {item.size ? Math.round((item.loaded / item.size) * 100) : 0}%
              </span>
            )}
            <span
              className="min-w-0 flex-1 truncate font-mono"
              title={item.key}
            >
              {item.key}
            </span>
            {item.error && (
              <span
                className="max-w-48 truncate text-destructive"
                title={item.error}
              >
                {item.error}
              </span>
            )}
            {(item.status === 'queued' || item.status === 'uploading') && (
              <Button
                variant="ghost"
                size="icon"
                className="size-6"
                aria-label={t('cancel')}
                onClick={() => onCancel(item.id)}
              >
                <X className="size-3.5" />
              </Button>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}
