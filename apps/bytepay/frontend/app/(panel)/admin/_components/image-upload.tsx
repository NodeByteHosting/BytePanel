'use client'

import { useRef, useState, useTransition } from 'react'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { ImageIcon, Trash2, Upload } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { removeImageAction, uploadImageAction } from '../config-actions'

const MAX_BYTES = 4 * 1024 * 1024

export function ImageUpload({
  target,
  id,
  imageUrl,
  disabled,
}: {
  target: 'categories' | 'products'
  id: number
  imageUrl: string | null
  disabled?: boolean
}) {
  const t = useTranslations('admin.images')
  const input = useRef<HTMLInputElement>(null)
  const [url, setUrl] = useState(imageUrl)
  const [pending, start] = useTransition()

  const upload = (file: File) => {
    if (file.size > MAX_BYTES) return void toast.error(t('tooBig'))
    const form = new FormData()
    form.append('image', file)
    start(async () => {
      const result = await uploadImageAction(target, id, form)
      if (!result.ok) return void toast.error(result.error)
      setUrl(result.data.image_url)
      toast.success(t('uploaded'))
    })
  }

  return (
    <div className="flex items-center gap-4">
      <div className="flex size-20 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-border/60 bg-muted/40">
        {url ? (
          <img src={url} alt="" className="size-full object-cover" />
        ) : (
          <ImageIcon className="size-6 text-muted-foreground" />
        )}
      </div>
      <div className="space-y-2">
        <input
          ref={input}
          type="file"
          accept="image/png,image/jpeg,image/webp,image/gif"
          className="hidden"
          onChange={(event) => {
            const file = event.target.files?.[0]
            if (file) upload(file)
            event.target.value = ''
          }}
        />
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="rounded-full"
            disabled={disabled || pending}
            onClick={() => input.current?.click()}
          >
            {pending ? <Spinner /> : <Upload className="size-3.5" />}
            {url ? t('replace') : t('upload')}
          </Button>
          {url && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="rounded-full text-destructive hover:text-destructive"
              disabled={disabled || pending}
              onClick={() =>
                start(async () => {
                  const result = await removeImageAction(target, id)
                  if (!result.ok) return void toast.error(result.error)
                  setUrl(null)
                })
              }
            >
              <Trash2 className="size-3.5" />
              {t('remove')}
            </Button>
          )}
        </div>
        <p className="text-xs text-muted-foreground">{t('hint')}</p>
      </div>
    </div>
  )
}
