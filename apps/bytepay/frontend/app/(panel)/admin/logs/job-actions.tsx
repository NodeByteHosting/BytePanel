'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { RotateCw, Trash2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { deleteJobAction, retryJobAction } from '../config-actions'

export function JobActions({ id }: { id: number }) {
  const t = useTranslations('admin.logs')
  const router = useRouter()
  const [pending, start] = useTransition()

  const run = (action: typeof retryJobAction, message: string) =>
    start(async () => {
      const result = await action(id)
      if (!result.ok) return void toast.error(result.error)
      toast.success(message)
      router.refresh()
    })

  return (
    <div className="flex flex-wrap gap-2">
      <Button
        size="sm"
        variant="outline"
        className="rounded-full"
        disabled={pending}
        onClick={() => run(retryJobAction, t('retried'))}
      >
        {pending ? <Spinner /> : <RotateCw className="size-3.5" />}
        {t('retry')}
      </Button>
      <Button
        size="sm"
        variant="ghost"
        className="rounded-full text-destructive hover:text-destructive"
        disabled={pending}
        onClick={() => run(deleteJobAction, t('discarded'))}
      >
        <Trash2 className="size-3.5" />
        {t('discard')}
      </Button>
    </div>
  )
}
