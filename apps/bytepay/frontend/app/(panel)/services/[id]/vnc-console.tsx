'use client'

import { useCallback, useEffect, useRef, useState } from 'react'

import { Button } from '@/packages/ui/components/ui/button'
import type RFB from '@novnc/novnc'
import { Keyboard, Maximize, RotateCw } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

import { getConsoleTokenAction } from './panel-actions'

type Phase = 'connecting' | 'connected' | 'disconnected'

export function VncConsole({ serviceId }: { serviceId: number }) {
  const t = useTranslations('serverPanel.console')
  const frame = useRef<HTMLDivElement>(null)
  const screen = useRef<HTMLDivElement>(null)
  const rfb = useRef<RFB | null>(null)
  const [phase, setPhase] = useState<Phase>('connecting')
  const [error, setError] = useState<string | null>(null)

  const connect = useCallback(async () => {
    rfb.current?.disconnect()
    rfb.current = null
    setPhase('connecting')
    setError(null)

    const [result, { default: RFBClient }] = await Promise.all([
      getConsoleTokenAction(serviceId),
      import('@novnc/novnc'),
    ])
    if (!result.ok) {
      setPhase('disconnected')
      setError(result.error)
      return
    }
    if (!screen.current) return

    const password = result.data.password ?? undefined
    const client = new RFBClient(screen.current, result.data.socket, {
      credentials: { password },
      wsProtocols: ['binary'],
    })
    client.scaleViewport = true
    client.background = '#000'
    rfb.current = client

    client.addEventListener('connect', () => {
      setPhase('connected')
      client.focus()
    })
    client.addEventListener('credentialsrequired', () =>
      client.sendCredentials({ password })
    )
    client.addEventListener('securityfailure', () => setError(t('vncAuth')))
    client.addEventListener('disconnect', (event) => {
      if (rfb.current !== client) return
      setPhase('disconnected')
      if (!(event as CustomEvent<{ clean: boolean }>).detail?.clean)
        setError((current) => current ?? t('vncFailed'))
    })
  }, [serviceId, t])

  useEffect(() => {
    let disposed = false
    import('@novnc/novnc').then(() => {
      if (!disposed) connect()
    })
    return () => {
      disposed = true
      const client = rfb.current
      rfb.current = null
      client?.disconnect()
    }
  }, [connect])

  return (
    <div
      ref={frame}
      className="overflow-hidden rounded-xl border border-border/60 bg-card"
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 px-4 py-2 text-xs">
        <span className="flex items-center gap-2 font-medium">
          <span
            className={cn(
              'size-2 rounded-full',
              phase === 'connected'
                ? 'bg-emerald-500'
                : phase === 'connecting'
                  ? 'animate-pulse bg-amber-500'
                  : 'bg-muted-foreground'
            )}
          />
          {t(phase)}
        </span>
        <div className="flex flex-wrap items-center gap-1">
          {phase === 'connected' && (
            <>
              <Button
                size="sm"
                variant="ghost"
                className="h-7 rounded-full"
                onClick={() => rfb.current?.sendCtrlAltDel()}
              >
                <Keyboard className="size-3.5" />
                {t('ctrlAltDel')}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                className="h-7 rounded-full"
                onClick={() => frame.current?.requestFullscreen?.()}
              >
                <Maximize className="size-3.5" />
                {t('fullscreen')}
              </Button>
            </>
          )}
          {phase === 'disconnected' && (
            <Button
              size="sm"
              variant="ghost"
              className="h-7 rounded-full"
              onClick={connect}
            >
              <RotateCw className="size-3.5" />
              {t('reconnect')}
            </Button>
          )}
        </div>
      </div>

      {error && (
        <p className="border-b border-border/60 bg-amber-500/5 px-4 py-2 text-xs text-amber-600 dark:text-amber-400">
          {error}
        </p>
      )}

      <div
        ref={screen}
        className="h-[min(70vh,36rem)] w-full bg-black in-[:fullscreen]:h-[calc(100vh-2.75rem)]"
      />

      <p className="border-t border-border/60 px-4 py-2 text-xs text-muted-foreground">
        {t('vncHint')}
      </p>
    </div>
  )
}
