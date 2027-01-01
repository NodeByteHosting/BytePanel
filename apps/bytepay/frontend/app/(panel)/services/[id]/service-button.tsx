'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { serviceButtonAction } from '../actions'

/** Server-extension button that runs a function on the server (and may return a link to open). */
export function ServiceFunctionButton({
  serviceId,
  fn,
  label,
}: {
  serviceId: number
  fn: string
  label: string
}) {
  const t = useTranslations('services.detail')
  const router = useRouter()
  const [pending, startTransition] = useTransition()

  const run = () =>
    startTransition(async () => {
      const result = await serviceButtonAction(serviceId, fn)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      if (result.url) window.open(result.url, '_blank', 'noopener,noreferrer')
      else toast.success(t('actionDone'))
      router.refresh()
    })

  return (
    <Button
      variant="outline"
      className="justify-between"
      disabled={pending}
      onClick={run}
    >
      {label}
      {pending && <Spinner />}
    </Button>
  )
}
