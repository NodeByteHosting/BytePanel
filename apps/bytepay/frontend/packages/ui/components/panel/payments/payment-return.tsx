'use client'

import { useEffect, useRef, useState } from 'react'

import { useRouter } from 'next/navigation'

import { CheckCircle2, Clock, XCircle } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { confirmPaymentAction } from '@/app/(panel)/invoices/actions'
import { Spinner } from '@/packages/ui/components/ui/spinner'

type Phase = 'checking' | 'paid' | 'failed' | 'slow'

const POLL_MS = 3000
const GIVE_UP_AFTER_MS = 90_000

interface PaymentReturnProps {
  invoiceId: number
  reference: string | null
  failed: boolean
}

export function PaymentReturn({ invoiceId, reference, failed }: PaymentReturnProps) {
  const t = useTranslations('payments.return')
  const router = useRouter()
  const [phase, setPhase] = useState<Phase>(failed ? 'failed' : 'checking')
  const started = useRef(false)

  useEffect(() => {
    if (failed || started.current) return
    started.current = true

    let cancelled = false
    const startedAt = Date.now()

    const finish = (next: Phase) => {
      if (cancelled) return
      setPhase(next)
      router.replace(`/invoices/${invoiceId}`, { scroll: false })
      router.refresh()
    }

    const check = async (first: boolean) => {
      const result = await confirmPaymentAction(invoiceId, first ? (reference ?? undefined) : undefined)
      if (cancelled) return

      if (result.ok && result.data.status === 'paid') return finish('paid')
      if (result.ok && result.data.last_transaction_failed) return finish('failed')
      if (Date.now() - startedAt > GIVE_UP_AFTER_MS) return setPhase('slow')

      setTimeout(() => check(false), POLL_MS)
    }

    check(true)
    return () => {
      cancelled = true
    }
  }, [failed, invoiceId, reference, router])

  const content = {
    checking: { icon: <Spinner className="size-5 text-primary" />, text: t('checking'), tone: 'border-primary/30 bg-primary/5' },
    paid: { icon: <CheckCircle2 className="size-5 text-emerald-500" />, text: t('paid'), tone: 'border-emerald-500/30 bg-emerald-500/5' },
    failed: { icon: <XCircle className="size-5 text-destructive" />, text: t('failed'), tone: 'border-destructive/30 bg-destructive/5' },
    slow: { icon: <Clock className="size-5 text-amber-500" />, text: t('slow'), tone: 'border-amber-500/30 bg-amber-500/5' },
  }[phase]

  return (
    <div role="status" className={`flex items-center gap-3 rounded-xl border p-4 text-sm ${content.tone}`}>
      {content.icon}
      {content.text}
    </div>
  )
}
