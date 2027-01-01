'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { Button } from '@/packages/ui/components/ui/button'
import { RefreshCw } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { syncLookingGlassAction } from '../system-actions'

export function SyncButton() {
  const t = useTranslations('admin.lookingGlass')
  const router = useRouter()
  const [pending, start] = useTransition()

  const sync = () =>
    start(async () => {
      const result = await syncLookingGlassAction()
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      if (result.data.servers === 0) toast.info(t('noServers'))
      else
        toast.success(
          t('synced', {
            created: result.data.created,
            updated: result.data.updated,
          })
        )
      for (const error of result.data.errors) toast.error(error)
      router.refresh()
    })

  return (
    <Button className="rounded-full" onClick={sync} disabled={pending}>
      <RefreshCw className={cn('size-4', pending && 'animate-spin')} />
      {t('sync')}
    </Button>
  )
}
