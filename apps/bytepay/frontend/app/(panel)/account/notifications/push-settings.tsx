'use client'

import { useEffect, useState, useTransition } from 'react'

import {
  pushConfigAction,
  subscribePushAction,
  unsubscribePushAction,
} from '@/app/(panel)/notifications/actions'
import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { BellOff, BellRing, Smartphone } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

type State =
  'checking' | 'unsupported' | 'unavailable' | 'denied' | 'off' | 'on'

function keyBytes(base64: string) {
  const padded = (base64 + '='.repeat((4 - (base64.length % 4)) % 4))
    .replace(/-/g, '+')
    .replace(/_/g, '/')
  const raw = atob(padded)
  return Uint8Array.from(raw, (char) => char.charCodeAt(0))
}

async function registration() {
  return (
    (await navigator.serviceWorker.getRegistration('/')) ??
    (await navigator.serviceWorker.register('/sw.js', { scope: '/' }))
  )
}

export function PushSettings() {
  const t = useTranslations('account.notifications.push')
  const [state, setState] = useState<State>('checking')
  const [publicKey, setPublicKey] = useState<string | null>(null)
  const [pending, start] = useTransition()

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      if (
        !('serviceWorker' in navigator) ||
        !('PushManager' in window) ||
        !('Notification' in window)
      ) {
        if (!cancelled) setState('unsupported')
        return
      }
      const config = await pushConfigAction()
      if (cancelled) return
      if (!config.ok || !config.data.supported || !config.data.public_key) {
        setState('unavailable')
        return
      }
      setPublicKey(config.data.public_key)
      if (Notification.permission === 'denied') {
        setState('denied')
        return
      }
      const existing = await (
        await registration()
      ).pushManager.getSubscription()
      if (!cancelled) setState(existing ? 'on' : 'off')
    })().catch(() => !cancelled && setState('unavailable'))
    return () => {
      cancelled = true
    }
  }, [])

  const enable = () =>
    start(async () => {
      if (!publicKey) return
      const permission = await Notification.requestPermission()
      if (permission !== 'granted') {
        setState(permission === 'denied' ? 'denied' : 'off')
        return
      }
      try {
        const reg = await registration()
        await navigator.serviceWorker.ready
        const subscription =
          (await reg.pushManager.getSubscription()) ??
          (await reg.pushManager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: keyBytes(publicKey),
          }))
        const json = subscription.toJSON() as {
          endpoint: string
          keys: { p256dh: string; auth: string }
        }
        const result = await subscribePushAction({
          endpoint: json.endpoint,
          keys: json.keys,
        })
        if (!result.ok) {
          await subscription.unsubscribe()
          toast.error(result.error)
          return
        }
        setState('on')
        toast.success(result.data.test_sent ? t('enabledTest') : t('enabled'))
      } catch {
        toast.error(t('failed'))
      }
    })

  const disable = () =>
    start(async () => {
      const subscription = await (
        await registration()
      ).pushManager.getSubscription()
      if (subscription) {
        await unsubscribePushAction(subscription.endpoint)
        await subscription.unsubscribe()
      }
      setState('off')
      toast.success(t('disabled'))
    })

  const message = state === 'checking' ? null : t(`states.${state}`)

  return (
    <div className="flex flex-col gap-4 rounded-xl border border-border/60 bg-card/60 p-4 sm:flex-row sm:items-center">
      <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
        {state === 'on' ? (
          <BellRing className="size-5" />
        ) : state === 'unsupported' ? (
          <Smartphone className="size-5" />
        ) : (
          <BellOff className="size-5" />
        )}
      </span>
      <div className="min-w-0 flex-1">
        <p className="font-medium">{t('title')}</p>
        <p className="text-sm text-muted-foreground">
          {message ?? t('checking')}
        </p>
      </div>
      {state === 'off' && (
        <Button className="rounded-full" onClick={enable} disabled={pending}>
          {pending && <Spinner />}
          {t('enable')}
        </Button>
      )}
      {state === 'on' && (
        <Button
          variant="outline"
          className="rounded-full"
          onClick={disable}
          disabled={pending}
        >
          {pending && <Spinner />}
          {t('disable')}
        </Button>
      )}
    </div>
  )
}
