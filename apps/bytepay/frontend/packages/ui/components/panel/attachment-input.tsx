'use client'

import { useRef, useState } from 'react'

import { Paperclip, X } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { Button } from '@/packages/ui/components/ui/button'
import { formatBytes } from '@/lib/format'

interface AttachmentInputProps {
  max: number
  maxKb: number
  error?: string
}

/**
 * File picker for ticket attachments. Keeps the selection in a real <input type=file>
 * so it's submitted with the form (server actions receive the File objects).
 */
export function AttachmentInput({ max, maxKb, error }: AttachmentInputProps) {
  const t = useTranslations('tickets.attachments')
  const input = useRef<HTMLInputElement>(null)
  const [files, setFiles] = useState<File[]>([])
  const [localError, setLocalError] = useState<string | null>(null)

  const sync = (next: File[]) => {
    const transfer = new DataTransfer()
    next.forEach((file) => transfer.items.add(file))
    if (input.current) input.current.files = transfer.files
    setFiles(next)
  }

  const add = (picked: FileList | null) => {
    if (!picked) return
    const tooBig = Array.from(picked).find((file) => file.size > maxKb * 1024)
    if (tooBig) {
      setLocalError(t('tooLarge', { name: tooBig.name, max: formatBytes(maxKb * 1024) }))
    } else {
      setLocalError(null)
    }
    const accepted = Array.from(picked).filter((file) => file.size <= maxKb * 1024)
    sync([...files, ...accepted].slice(0, max))
  }

  return (
    <div className="grid gap-2">
      <input ref={input} type="file" name="attachments" multiple className="hidden" onChange={(event) => add(event.target.files)} />
      {files.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {files.map((file, index) => (
            <li key={`${file.name}-${index}`} className="flex items-center gap-1.5 rounded-lg border border-border/70 bg-muted/40 py-1 pl-2.5 pr-1 text-xs">
              <span className="max-w-48 truncate">{file.name}</span>
              <span className="text-muted-foreground">{formatBytes(file.size)}</span>
              <button
                type="button"
                onClick={() => sync(files.filter((_, i) => i !== index))}
                className="rounded p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground"
                aria-label={t('remove', { name: file.name })}
              >
                <X className="size-3.5" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex items-center gap-3">
        <Button type="button" variant="outline" size="sm" className="rounded-full" disabled={files.length >= max} onClick={() => input.current?.click()}>
          <Paperclip />
          {t('add')}
        </Button>
        <span className="text-xs text-muted-foreground">{t('limits', { max, size: formatBytes(maxKb * 1024) })}</span>
      </div>
      {(localError || error) && <p className="text-sm text-destructive">{localError ?? error}</p>}
    </div>
  )
}
