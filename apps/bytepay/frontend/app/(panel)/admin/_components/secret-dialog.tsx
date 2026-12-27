'use client'

import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/packages/ui/components/ui/dialog'
import { TriangleAlert } from 'lucide-react'
import { useTranslations } from 'next-intl'

export function SecretDialog({
  secret,
  title,
  label,
  extra,
  onClose,
}: {
  secret: string | null
  title: string
  label: string
  extra?: React.ReactNode
  onClose: () => void
}) {
  const t = useTranslations('admin.system')

  return (
    <Dialog open={!!secret} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="flex items-start gap-2 text-amber-600 dark:text-amber-400">
            <TriangleAlert className="mt-0.5 size-4 shrink-0" />
            {t('shownOnce')}
          </DialogDescription>
        </DialogHeader>
        {extra}
        <div className="grid gap-1.5">
          <p className="text-sm font-medium">{label}</p>
          <div className="flex items-center gap-2 rounded-xl border border-border/60 bg-muted/40 py-1 pl-3 pr-1">
            <code className="min-w-0 flex-1 select-all break-all font-mono text-xs">
              {secret}
            </code>
            {secret && <CopyButton value={secret} />}
          </div>
        </div>
        <DialogFooter>
          <Button className="rounded-full" onClick={onClose}>
            {t('copiedIt')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
