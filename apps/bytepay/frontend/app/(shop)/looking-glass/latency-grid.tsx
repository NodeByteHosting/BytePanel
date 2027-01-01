'use client'

import { useCallback, useEffect, useState } from 'react'

import type { LookingGlassLocation } from '@/packages/core/types/api'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Download,
  Gamepad2,
  Globe,
  RefreshCw,
  Server,
  Trophy,
} from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

const ROUNDS = 6
const TIMEOUT_MS = 4000

type Result = { samples: number[]; failed: boolean }

const flag = (code: string | null) =>
  code && /^[A-Z]{2}$/.test(code)
    ? String.fromCodePoint(
        ...[...code].map((char) => 127397 + char.charCodeAt(0))
      )
    : null

const median = (values: number[]) => {
  const sorted = [...values].sort((a, b) => a - b)
  const middle = Math.floor(sorted.length / 2)
  return sorted.length % 2
    ? sorted[middle]
    : (sorted[middle - 1] + sorted[middle]) / 2
}

const jitter = (values: number[]) =>
  values.length < 2
    ? 0
    : values
        .slice(1)
        .reduce(
          (sum, value, index) => sum + Math.abs(value - values[index]),
          0
        ) /
      (values.length - 1)

async function probe(url: string, round: number): Promise<number | null> {
  const target = `${url}${url.includes('?') ? '&' : '?'}lg=${Date.now()}-${round}`
  const started = performance.now()
  try {
    await fetch(target, {
      mode: 'no-cors',
      cache: 'no-store',
      credentials: 'omit',
      referrerPolicy: 'no-referrer',
      signal: AbortSignal.timeout(TIMEOUT_MS),
    })
    return performance.now() - started
  } catch {
    return null
  }
}

async function measure(
  locations: LookingGlassLocation[],
  onUpdate: (id: number, result: Result) => void,
  cancelled: () => boolean
) {
  const state = new Map<number, Result>(
    locations.map((location) => [location.id, { samples: [], failed: false }])
  )
  for (let round = 0; round < ROUNDS; round++) {
    for (const location of locations) {
      if (cancelled()) return
      const current = state.get(location.id)!
      if (current.failed) continue
      const time = await probe(location.ping_url, round)
      const next =
        time === null
          ? { ...current, failed: current.samples.length === 0 }
          : {
              ...current,
              samples:
                round === 0 ? current.samples : [...current.samples, time],
            }
      state.set(location.id, next)
      if (round > 0 || next.failed) onUpdate(location.id, next)
    }
  }
}

function tone(ms: number) {
  if (ms < 60) return 'text-emerald-600 dark:text-emerald-400'
  if (ms < 150) return 'text-amber-600 dark:text-amber-400'
  return 'text-destructive'
}

function barTone(ms: number) {
  if (ms < 60) return 'bg-emerald-500'
  if (ms < 150) return 'bg-amber-500'
  return 'bg-destructive'
}

export function LatencyGrid({
  locations,
}: {
  locations: LookingGlassLocation[]
}) {
  const t = useTranslations('lookingGlass')
  const [results, setResults] = useState<Record<number, Result>>({})
  const [running, setRunning] = useState(true)
  const [runId, setRunId] = useState(0)

  const update = useCallback(
    (id: number, result: Result) =>
      setResults((current) => ({ ...current, [id]: result })),
    []
  )

  useEffect(() => {
    let cancelled = false
    measure(locations, update, () => cancelled).finally(() => {
      if (!cancelled) setRunning(false)
    })
    return () => {
      cancelled = true
    }
  }, [locations, update, runId])

  const rerun = () => {
    setResults({})
    setRunning(true)
    setRunId((id) => id + 1)
  }

  const scored = locations
    .map((location) => ({ location, result: results[location.id] }))
    .map((entry) => ({
      ...entry,
      ms: entry.result?.samples.length ? median(entry.result.samples) : null,
    }))
  const best = running
    ? null
    : scored
        .filter((entry) => entry.ms !== null)
        .sort((a, b) => a.ms! - b.ms!)[0]?.location.id

  return (
    <div className="grid gap-6">
      <div className="flex flex-col gap-3 rounded-2xl border border-border/60 bg-card/60 p-4 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-sm text-muted-foreground">
          {running ? t('measuring') : t('measured', { rounds: ROUNDS - 1 })}
        </p>
        <Button
          variant="outline"
          className="rounded-full"
          onClick={rerun}
          disabled={running}
        >
          <RefreshCw className={cn('size-4', running && 'animate-spin')} />
          {t('runAgain')}
        </Button>
      </div>

      <ul className="grid gap-4 md:grid-cols-2">
        {scored.map(({ location, result, ms }) => {
          const samples = result?.samples ?? []
          const emoji = flag(location.country_code)
          return (
            <li
              key={location.id}
              className={cn(
                'grid gap-4 rounded-2xl border bg-card/60 p-5 transition-colors',
                best === location.id
                  ? 'border-primary/60 ring-1 ring-primary/30'
                  : 'border-border/60'
              )}
            >
              <div className="flex items-start gap-3">
                <span className="flex size-11 shrink-0 items-center justify-center rounded-xl bg-muted text-2xl">
                  {emoji ?? <Globe className="size-5 text-muted-foreground" />}
                </span>
                <div className="min-w-0 flex-1">
                  <p className="flex flex-wrap items-center gap-2 font-semibold">
                    <span className="truncate">{location.name}</span>
                    {best === location.id && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2 py-0.5 text-[11px] font-medium text-primary">
                        <Trophy className="size-3" />
                        {t('best')}
                      </span>
                    )}
                  </p>
                  {location.city && (
                    <p className="truncate text-sm text-muted-foreground">
                      {location.city}
                    </p>
                  )}
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {location.services.map((service) => (
                      <span
                        key={service}
                        className="inline-flex items-center gap-1 rounded-full bg-muted px-2 py-0.5 text-[11px] font-medium text-muted-foreground"
                      >
                        {service === 'game' ? (
                          <Gamepad2 className="size-3" />
                        ) : (
                          <Server className="size-3" />
                        )}
                        {t(`services.${service}`)}
                      </span>
                    ))}
                  </div>
                </div>
                <div className="shrink-0 text-right" aria-live="polite">
                  {result?.failed ? (
                    <p className="text-sm font-medium text-destructive">
                      {t('unreachable')}
                    </p>
                  ) : ms === null ? (
                    <p className="text-sm text-muted-foreground">
                      {t('testing')}
                    </p>
                  ) : (
                    <>
                      <p
                        className={cn(
                          'text-2xl font-bold tabular-nums',
                          tone(ms)
                        )}
                      >
                        {Math.round(ms)}
                        <span className="ml-0.5 text-sm font-medium">ms</span>
                      </p>
                      <p className="text-xs tabular-nums text-muted-foreground">
                        {t('jitter', { ms: Math.round(jitter(samples)) })}
                      </p>
                    </>
                  )}
                </div>
              </div>

              <div className="flex h-8 items-end gap-1" aria-hidden>
                {Array.from({ length: ROUNDS - 1 }, (_, index) => {
                  const value = samples[index]
                  return (
                    <span
                      key={index}
                      className={cn(
                        'flex-1 rounded-sm',
                        value === undefined ? 'bg-muted' : barTone(value)
                      )}
                      style={{
                        height:
                          value === undefined
                            ? '15%'
                            : `${Math.max(15, Math.min(100, (value / 250) * 100))}%`,
                        opacity: value === undefined ? 1 : 0.7,
                      }}
                    />
                  )
                })}
              </div>

              {(location.test_host || location.ipv4 || location.ipv6) && (
                <dl className="grid gap-1.5 text-sm">
                  {[
                    { label: t('host'), value: location.test_host },
                    { label: 'IPv4', value: location.ipv4 },
                    { label: 'IPv6', value: location.ipv6 },
                  ]
                    .filter(
                      (row): row is { label: string; value: string } =>
                        !!row.value
                    )
                    .map((row) => (
                      <div
                        key={row.label}
                        className="flex items-center gap-2 rounded-lg bg-muted/40 py-0.5 pl-3 pr-0.5"
                      >
                        <dt className="w-12 shrink-0 text-xs text-muted-foreground">
                          {row.label}
                        </dt>
                        <dd className="min-w-0 flex-1 truncate font-mono text-xs">
                          {row.value}
                        </dd>
                        <CopyButton value={row.value} />
                      </div>
                    ))}
                </dl>
              )}

              {location.test_files.length > 0 && (
                <div className="flex flex-wrap gap-2">
                  {location.test_files.map((file) => (
                    <Button
                      key={file.url}
                      asChild
                      variant="outline"
                      size="sm"
                      className="rounded-full"
                    >
                      <a href={file.url} download rel="noreferrer">
                        <Download className="size-3.5" />
                        {file.label}
                      </a>
                    </Button>
                  ))}
                </div>
              )}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
