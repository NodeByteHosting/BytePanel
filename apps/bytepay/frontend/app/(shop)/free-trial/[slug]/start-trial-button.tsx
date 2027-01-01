'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Rocket } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { startTrialAction } from '../actions'

export function StartTrialButton({ slug }: { slug: string }) {
  const t = useTranslations('freeTrial')
  const router = useRouter()
  const [pending, start] = useTransition()

  return (
    <Button
      size="lg"
      className="h-12 w-full rounded-full text-base sm:w-auto sm:px-10"
      disabled={pending}
      onClick={() =>
        start(async () => {
          const result = await startTrialAction(slug)
          if (!result.ok) return void toast.error(result.error)
          toast.success(result.manual ? t('requested') : t('started'))
          router.push(`/services/${result.serviceId}`)
        })
      }
    >
      {pending ? <Spinner /> : <Rocket className="size-5" />}
      {t('start')}
    </Button>
  )
}
