'use client'

import { useEffect, useRef, useState } from 'react'

import { useRouter } from 'next/navigation'

import { Spinner } from '@/packages/ui/components/ui/spinner'
import { CheckCircle2, XCircle } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { confirmPaymentMethodAction } from '../billing-actions'

type Phase = 'checking' | 'added' | 'failed'

interface SetupReturnProps {
  gatewayId: number
  reference: string | null
  failed: boolean
}

export function SetupReturn({
  gatewayId,
  reference,
  failed,
}: SetupReturnProps) {
  const t = useTranslations('account.paymentMethods')
  const router = useRouter()
  const [phase, setPhase] = useState<Phase>(
    failed || !reference ? 'failed' : 'checking'
  )
  const started = useRef(false)

  useEffect(() => {
    if (started.current) return
    started.current = true

    const done = (next: Phase) => {
      setPhase(next)
      router.replace('/account/payment-methods', { scroll: false })
      router.refresh()
    }

    if (failed || !reference) return done('failed')

    confirmPaymentMethodAction(gatewayId, reference).then((result) =>
      done(result.ok ? 'added' : 'failed')
    )
  }, [failed, gatewayId, reference, router])

  const content = {
    checking: {
      icon: <Spinner className="size-5 text-primary" />,
      text: t('returnChecking'),
      tone: 'border-primary/30 bg-primary/5',
    },
    added: {
      icon: <CheckCircle2 className="size-5 text-emerald-500" />,
      text: t('returnAdded'),
      tone: 'border-emerald-500/30 bg-emerald-500/5',
    },
    failed: {
      icon: <XCircle className="size-5 text-destructive" />,
      text: t('returnFailed'),
      tone: 'border-destructive/30 bg-destructive/5',
    },
  }[phase]

  return (
    <div
      role="status"
      className={`flex items-center gap-3 rounded-xl border p-4 text-sm ${content.tone}`}
    >
      {content.icon}
      {content.text}
    </div>
  )
}
