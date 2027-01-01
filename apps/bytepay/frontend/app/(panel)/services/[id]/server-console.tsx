'use client'

import { useCallback, useEffect, useRef, useState } from 'react'

import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import type { FitAddon } from '@xterm/addon-fit'
import type { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { CornerDownLeft, RotateCw } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cssVarToHex } from '@/lib/css-color'
import { cn } from '@/lib/utils'

import { getConsoleTokenAction } from './panel-actions'

type Phase = 'connecting' | 'connected' | 'disconnected'

interface WingsMessage {
  event: string
  args?: string[]
}

const MAX_RETRIES = 5
const ORIGIN_ERROR = 'origin'
const HISTORY_LIMIT = 50

export function ServerConsole({
  serviceId,
  online,
}: {
  serviceId: number
  online: boolean
}) {
  const t = useTranslations('serverPanel.console')
  const container = useRef<HTMLDivElement>(null)
  const terminal = useRef<Terminal | null>(null)
  const fit = useRef<FitAddon | null>(null)
  const socket = useRef<WebSocket | null>(null)
  const retries = useRef(0)
  const closing = useRef(false)
  const [phase, setPhase] = useState<Phase>('connecting')
  const [error, setError] = useState<string | null>(null)
  const [command, setCommand] = useState('')
  const reconnect = useRef<() => void>(() => {})
  const history = useRef<string[]>([])
  const historyIndex = useRef(-1)

  const write = (line: string) =>
    terminal.current?.writeln(line.replace(/\r?\n$/, ''))

  const connect = useCallback(async () => {
    socket.current?.close()
    setPhase('connecting')
    setError(null)

    const result = await getConsoleTokenAction(serviceId)
    if (!result.ok) {
      setPhase('disconnected')
      setError(result.error)
      return
    }

    let authed = false
    const ws = new WebSocket(result.data.socket)
    socket.current = ws

    const auth = (token: string) =>
      ws.send(JSON.stringify({ event: 'auth', args: [token] }))

    ws.onopen = () => auth(result.data.token)

    ws.onmessage = async (message) => {
      let data: WingsMessage
      try {
        data = JSON.parse(message.data)
      } catch {
        return
      }

      switch (data.event) {
        case 'auth success':
          // A fresh socket replays the log history; a token refresh on the same socket doesn't
          if (!authed) {
            terminal.current?.reset()
            ws.send(JSON.stringify({ event: 'send logs', args: [null] }))
          }
          authed = true
          retries.current = 0
          setPhase('connected')
          break
        case 'console output':
        case 'install output':
          data.args?.forEach((line) => write(line))
          break
        case 'daemon message':
          data.args?.forEach((line) =>
            write(`\x1b[33m[NodeByte] ${line}\x1b[0m`)
          )
          break
        case 'daemon error':
          data.args?.forEach((line) =>
            write(`\x1b[31m[NodeByte] ${line}\x1b[0m`)
          )
          break
        case 'token expiring': {
          const fresh = await getConsoleTokenAction(serviceId)
          if (fresh.ok && ws.readyState === WebSocket.OPEN)
            auth(fresh.data.token)
          break
        }
        case 'token expired':
        case 'jwt error':
          ws.close()
          break
      }
    }

    ws.onclose = () => {
      if (socket.current !== ws || closing.current) return
      setPhase('disconnected')
      // Wings refuses origins it doesn't know before authenticating
      if (!authed && retries.current === 0) setError(ORIGIN_ERROR)
      if (retries.current < MAX_RETRIES) {
        const delay = 1000 * 2 ** retries.current++
        setTimeout(() => {
          if (!closing.current) reconnect.current()
        }, delay)
      }
    }
  }, [serviceId])

  useEffect(() => {
    reconnect.current = connect
  }, [connect])

  useEffect(() => {
    let disposed = false
    closing.current = false
    let observer: ResizeObserver | null = null

    ;(async () => {
      const [{ Terminal }, { FitAddon }] = await Promise.all([
        import('@xterm/xterm'),
        import('@xterm/addon-fit'),
      ])
      if (disposed || !container.current) return

      const term = new Terminal({
        convertEol: true,
        disableStdin: true,
        cursorBlink: false,
        fontFamily: `${getComputedStyle(document.documentElement).getPropertyValue('--font-geist-mono').trim() || 'ui-monospace'}, ui-monospace, monospace`,
        fontSize: 13,
        lineHeight: 1.35,
        scrollback: 2000,
        theme: {
          background: cssVarToHex('--card', '#0b1020'),
          foreground: cssVarToHex('--foreground', '#e2e8f0'),
          cursor: cssVarToHex('--primary', '#60a5fa'),
          selectionBackground: '#60a5fa55',
        },
      })
      const fitAddon = new FitAddon()
      term.loadAddon(fitAddon)
      term.open(container.current)
      fitAddon.fit()
      terminal.current = term
      fit.current = fitAddon

      observer = new ResizeObserver(() => fitAddon.fit())
      observer.observe(container.current)

      connect()
    })()

    return () => {
      disposed = true
      closing.current = true
      observer?.disconnect()
      socket.current?.close()
      terminal.current?.dispose()
      terminal.current = null
    }
  }, [connect])

  const send = (event: React.FormEvent) => {
    event.preventDefault()
    const value = command.trim()
    if (!value || socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(
      JSON.stringify({ event: 'send command', args: [value] })
    )
    history.current = [
      value,
      ...history.current.filter((entry) => entry !== value),
    ].slice(0, HISTORY_LIMIT)
    historyIndex.current = -1
    setCommand('')
  }

  const browseHistory = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return
    event.preventDefault()
    const next =
      event.key === 'ArrowUp'
        ? Math.min(historyIndex.current + 1, history.current.length - 1)
        : Math.max(historyIndex.current - 1, -1)
    historyIndex.current = next
    setCommand(next === -1 ? '' : (history.current[next] ?? ''))
  }

  return (
    <div className="overflow-hidden rounded-xl border border-border/60 bg-card">
      <div className="flex items-center justify-between gap-3 border-b border-border/60 px-4 py-2.5 text-xs">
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
        {phase === 'disconnected' && (
          <Button
            size="sm"
            variant="ghost"
            className="h-7 rounded-full"
            onClick={() => {
              retries.current = 0
              connect()
            }}
          >
            <RotateCw className="size-3.5" />
            {t('reconnect')}
          </Button>
        )}
      </div>

      {error && (
        <p className="border-b border-border/60 bg-amber-500/5 px-4 py-2 text-xs text-amber-600 dark:text-amber-400">
          {error === ORIGIN_ERROR ? t('origin') : error}
        </p>
      )}
      {!online && phase === 'connected' && (
        <p className="border-b border-border/60 px-4 py-2 text-xs text-muted-foreground">
          {t('offline')}
        </p>
      )}

      <div ref={container} className="h-[26rem] px-3 py-2" />

      <form
        onSubmit={send}
        className="flex items-center gap-2 border-t border-border/60 p-2"
      >
        <span className="pl-2 font-mono text-sm text-primary">$</span>
        <Input
          value={command}
          onChange={(event) => setCommand(event.target.value)}
          onKeyDown={browseHistory}
          placeholder={t('placeholder')}
          aria-label={t('placeholder')}
          disabled={phase !== 'connected'}
          autoComplete="off"
          spellCheck={false}
          className="h-9 flex-1 border-0 bg-transparent font-mono text-sm shadow-none focus-visible:ring-0"
        />
        <Button
          type="submit"
          size="sm"
          className="rounded-full"
          disabled={phase !== 'connected' || !command.trim()}
        >
          <CornerDownLeft className="size-3.5" />
          {t('send')}
        </Button>
      </form>
    </div>
  )
}
