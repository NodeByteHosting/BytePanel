'use client'

import { useCallback, useEffect, useRef, useState, useTransition } from 'react'

import type {
  PanelAction,
  PanelDetail,
  PanelState,
  PanelUsage,
  PowerSignal,
  ServicePanel,
} from '@/packages/core/types/api'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/packages/ui/components/ui/alert-dialog'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/packages/ui/components/ui/dialog'
import { Label } from '@/packages/ui/components/ui/label'
import { Progress } from '@/packages/ui/components/ui/progress'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  Clock,
  Cpu,
  ExternalLink,
  Gauge,
  HardDrive,
  KeyRound,
  type LucideIcon,
  MemoryStick,
  MonitorOff,
  MonitorPlay,
  Play,
  RefreshCcw,
  RotateCw,
  Square,
  SquareTerminal,
  Wrench,
  Zap,
} from 'lucide-react'
import { useFormatter, useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  getServicePanelAction,
  runPanelAction,
  sendPowerSignalAction,
} from './panel-actions'

const POLL_MS = 15_000
const FAST_POLL_MS = 3_000
const FAST_POLL_FOR_MS = 30_000

export const STATE_TONES: Record<PanelState, string> = {
  running: 'bg-emerald-500',
  starting: 'bg-amber-500 animate-pulse',
  stopping: 'bg-amber-500 animate-pulse',
  installing: 'bg-primary animate-pulse',
  stopped: 'bg-muted-foreground',
  offline: 'bg-muted-foreground',
  suspended: 'bg-destructive',
  unknown: 'bg-muted-foreground/50',
}

const POWER_ICONS: Record<PowerSignal, LucideIcon> = {
  start: Play,
  stop: Square,
  restart: RotateCw,
  kill: Zap,
}

const USAGE_ICONS: Record<string, LucideIcon> = {
  cpu: Cpu,
  memory: MemoryStick,
  disk: HardDrive,
  traffic: Gauge,
  network_in: ArrowDownToLine,
  network_out: ArrowUpFromLine,
  uptime: Clock,
}

const ACTION_ICONS: Record<string, LucideIcon> = {
  console: SquareTerminal,
  reset_password: KeyRound,
  rebuild: RefreshCcw,
  reinstall: RefreshCcw,
  sso: ExternalLink,
  vnc_enable: MonitorPlay,
  vnc_credentials: KeyRound,
  vnc_disable: MonitorOff,
}

export type LoadedPanel = Extract<ServicePanel, { available: true }>

/** Live panel data, polled while the tab is visible and faster right after a change. */
export function useServicePanel(serviceId: number, enabled: boolean) {
  const [panel, setPanel] = useState<ServicePanel | null>(null)
  const [failed, setFailed] = useState(false)
  const fastUntil = useRef(0)

  const refresh = useCallback(async () => {
    const result = await getServicePanelAction(serviceId)
    if (result.ok) {
      setPanel(result.data)
      setFailed(false)
    } else {
      setFailed(true)
    }
  }, [serviceId])

  useEffect(() => {
    if (!enabled) return
    let timer: ReturnType<typeof setTimeout>
    let cancelled = false

    const tick = async () => {
      if (document.visibilityState === 'visible') await refresh()
      if (cancelled) return
      timer = setTimeout(
        tick,
        Date.now() < fastUntil.current ? FAST_POLL_MS : POLL_MS
      )
    }
    tick()

    const onVisible = () => document.visibilityState === 'visible' && refresh()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      cancelled = true
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [enabled, refresh])

  const afterChange = useCallback(() => {
    fastUntil.current = Date.now() + FAST_POLL_FOR_MS
    refresh()
  }, [refresh])

  const loading = enabled && !panel && !failed
  const loaded =
    panel && panel.supported && panel.available ? (panel as LoadedPanel) : null
  const unavailable =
    enabled && (failed || (!!panel && panel.supported && !panel.available))
  const error =
    panel && panel.supported && !panel.available ? (panel.error ?? null) : null

  return { loaded, loading, unavailable, error, afterChange }
}

export function StatusDot({ state }: { state: PanelState }) {
  return (
    <span className="relative flex size-2.5">
      {state === 'running' && (
        <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-500 opacity-40" />
      )}
      <span
        className={cn(
          'relative inline-flex size-2.5 rounded-full',
          STATE_TONES[state]
        )}
      />
    </span>
  )
}

export function PowerControls({
  serviceId,
  signals,
  state,
  onSent,
}: {
  serviceId: number
  signals: PowerSignal[]
  state: PanelState
  onSent: () => void
}) {
  const t = useTranslations('serverPanel.power')
  const [pending, startTransition] = useTransition()
  const [confirming, setConfirming] = useState<PowerSignal | null>(null)

  const send = (signal: PowerSignal) =>
    startTransition(async () => {
      const result = await sendPowerSignalAction(serviceId, signal)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('sent', { signal: t(signal) }))
      onSent()
    })

  // Stopping or killing a running server interrupts players/users: confirm first
  const needsConfirm = (signal: PowerSignal) =>
    signal === 'kill' || (signal === 'stop' && state === 'running')
  const disabled = (signal: PowerSignal) =>
    pending ||
    (signal === 'start' && (state === 'running' || state === 'starting')) ||
    (signal !== 'start' && state === 'stopped')

  return (
    <div className="flex flex-wrap gap-2">
      {signals.map((signal) => {
        const Icon = POWER_ICONS[signal]
        return (
          <Button
            key={signal}
            variant={signal === 'start' ? 'default' : 'outline'}
            size="sm"
            className={cn(
              'rounded-full',
              signal === 'kill' && 'text-destructive hover:text-destructive'
            )}
            disabled={disabled(signal)}
            onClick={() =>
              needsConfirm(signal) ? setConfirming(signal) : send(signal)
            }
          >
            {pending ? <Spinner /> : <Icon className="size-4" />}
            {t(signal)}
          </Button>
        )
      })}
      <AlertDialog
        open={confirming !== null}
        onOpenChange={(open) => !open && setConfirming(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {confirming && t(`confirm.${confirming}`)}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t('confirmDescription')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel')}</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                if (confirming) send(confirming)
                setConfirming(null)
              }}
            >
              {confirming && t(confirming)}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

export function UsageTile({ usage }: { usage: PanelUsage }) {
  const t = useTranslations('serverPanel')
  const format = useFormatter()
  const Icon = USAGE_ICONS[usage.key] ?? Gauge

  const value = (amount: number | null) => {
    if (amount === null) return '—'
    switch (usage.unit) {
      case 'bytes':
        return formatBytes(amount)
      case 'megabytes':
        return formatBytes(amount * 1024 * 1024)
      case 'percent':
        return `${format.number(amount, { maximumFractionDigits: 1 })}%`
      case 'ms':
        return formatDuration(amount)
      default:
        return format.number(amount)
    }
  }

  const ratio =
    usage.used !== null && usage.limit
      ? Math.min(100, (usage.used / usage.limit) * 100)
      : null
  const unlimited =
    usage.limit === null &&
    usage.unit !== 'ms' &&
    ['memory', 'disk', 'cpu'].includes(usage.key)

  return (
    <div className="rounded-xl border border-border/60 bg-card/60 p-4">
      <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
        <Icon className="size-3.5" />
        {usage.label}
      </div>
      <p className="mt-2 text-xl font-bold tabular-nums">{value(usage.used)}</p>
      <p className="text-xs text-muted-foreground">
        {usage.limit !== null
          ? t('ofLimit', { limit: value(usage.limit) })
          : unlimited
            ? t('unlimited')
            : ' '}
      </p>
      {ratio !== null && (
        <Progress
          value={ratio}
          className={cn(
            'mt-3 h-1.5',
            ratio > 90 && '[&>div]:bg-destructive',
            ratio > 75 && ratio <= 90 && '[&>div]:bg-amber-500'
          )}
        />
      )}
    </div>
  )
}

export function DetailList({ details }: { details: PanelDetail[] }) {
  return (
    <dl className="grid gap-x-6 gap-y-4 sm:grid-cols-2">
      {details.map((detail) => (
        <div key={detail.label} className="min-w-0 space-y-1">
          <dt className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            {detail.label}
          </dt>
          <dd className="flex items-center gap-2">
            {detail.copy ? (
              <>
                <code className="min-w-0 flex-1 truncate rounded-md bg-muted/60 px-2.5 py-1.5 font-mono text-sm">
                  {detail.value}
                </code>
                <CopyButton value={detail.value} />
              </>
            ) : (
              <span className="text-sm font-medium">{detail.value}</span>
            )}
          </dd>
        </div>
      ))}
    </dl>
  )
}

function formatDuration(ms: number): string {
  const seconds = Math.floor(ms / 1000)
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${minutes}m`
  return `${minutes}m`
}

const cardClass =
  'group flex h-full w-full items-start gap-3 rounded-xl border border-border/60 bg-card/60 p-4 text-left transition-colors hover:border-primary/40 hover:bg-primary/5 disabled:opacity-60'

function CardBody({
  icon: Icon,
  label,
  description,
  danger,
  trailing,
}: {
  icon: LucideIcon
  label: string
  description?: string | null
  danger?: boolean
  trailing?: React.ReactNode
}) {
  return (
    <>
      <span
        className={cn(
          'flex size-9 shrink-0 items-center justify-center rounded-lg',
          danger
            ? 'bg-destructive/10 text-destructive'
            : 'bg-primary/10 text-primary'
        )}
      >
        <Icon className="size-4" />
      </span>
      <span className="min-w-0 flex-1">
        <span
          className={cn(
            'block text-sm font-semibold',
            danger && 'text-destructive'
          )}
        >
          {label}
        </span>
        {description && (
          <span className="mt-0.5 block text-xs text-muted-foreground">
            {description}
          </span>
        )}
      </span>
      {trailing}
    </>
  )
}

export function LinkCard({ label, url }: { label: string; url: string }) {
  return (
    <a
      href={url}
      target="_blank"
      rel="noopener noreferrer"
      className={cardClass}
    >
      <CardBody
        icon={ExternalLink}
        label={label}
        trailing={
          <ExternalLink className="size-4 shrink-0 text-muted-foreground transition-colors group-hover:text-primary" />
        }
      />
    </a>
  )
}

export function ActionCard({
  serviceId,
  action,
  onDone,
}: {
  serviceId: number
  action: PanelAction
  onDone: () => void
}) {
  const t = useTranslations('serverPanel')
  const [open, setOpen] = useState(false)
  const [values, setValues] = useState<Record<string, string>>({})
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [secrets, setSecrets] = useState<{ label: string; value: string }[]>([])
  const [pending, startTransition] = useTransition()

  const needsDialog = action.fields.length > 0 || action.confirm !== null

  const run = () =>
    startTransition(async () => {
      setErrors({})
      const result = await runPanelAction(serviceId, action.id, values)
      if (!result.ok) {
        if (result.fieldErrors) setErrors(result.fieldErrors)
        toast.error(result.error)
        return
      }
      setOpen(false)
      setValues({})
      if (result.data.url)
        window.open(result.data.url, '_blank', 'noopener,noreferrer')
      const shown = result.data.secrets?.length
        ? result.data.secrets
        : result.data.secret
          ? [result.data.secret]
          : []
      if (shown.length > 0) setSecrets(shown)
      if (result.data.message) toast.success(result.data.message)
      onDone()
    })

  return (
    <>
      <button
        type="button"
        className={cardClass}
        disabled={pending}
        onClick={() => (needsDialog ? setOpen(true) : run())}
      >
        <CardBody
          icon={ACTION_ICONS[action.id] ?? Wrench}
          label={action.label}
          description={action.description}
          danger={action.danger}
          trailing={pending ? <Spinner /> : null}
        />
      </button>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{action.label}</DialogTitle>
            <DialogDescription>
              {action.confirm ?? action.description}
            </DialogDescription>
          </DialogHeader>
          {action.fields.map((field) => (
            <div key={field.name} className="grid gap-2">
              <Label htmlFor={`${action.id}-${field.name}`}>
                {field.label}
              </Label>
              <Select
                value={values[field.name]}
                onValueChange={(value) =>
                  setValues({ ...values, [field.name]: value })
                }
              >
                <SelectTrigger
                  id={`${action.id}-${field.name}`}
                  className="h-11 w-full"
                >
                  <SelectValue placeholder={t('choose')} />
                </SelectTrigger>
                <SelectContent>
                  {groupOptions(field.options ?? []).map(([group, options]) => (
                    <SelectGroup key={group ?? 'default'}>
                      {group && <SelectLabel>{group}</SelectLabel>}
                      {options.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                          {option.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  ))}
                </SelectContent>
              </Select>
              {errors[field.name] && (
                <p className="text-sm text-destructive">{errors[field.name]}</p>
              )}
            </div>
          ))}
          <DialogFooter className="gap-2">
            <Button
              variant="ghost"
              className="rounded-full"
              onClick={() => setOpen(false)}
            >
              {t('power.cancel')}
            </Button>
            <Button
              variant={action.danger ? 'destructive' : 'default'}
              className="rounded-full"
              disabled={
                pending ||
                action.fields.some((f) => f.required && !values[f.name])
              }
              onClick={run}
            >
              {pending && <Spinner />}
              {action.label}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={secrets.length > 0}
        onOpenChange={(next) => !next && setSecrets([])}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {secrets.length === 1 ? secrets[0].label : action.label}
            </DialogTitle>
            <DialogDescription>{t('secretOnce')}</DialogDescription>
          </DialogHeader>
          <div className="grid gap-3">
            {secrets.map((secret) => (
              <div key={secret.label} className="grid gap-1.5">
                {secrets.length > 1 && (
                  <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                    {secret.label}
                  </span>
                )}
                <div className="flex items-center gap-2">
                  <code className="min-w-0 flex-1 break-all rounded-md bg-muted/60 px-3 py-2 font-mono text-sm">
                    {secret.value}
                  </code>
                  <CopyButton value={secret.value} />
                </div>
              </div>
            ))}
          </div>
          <DialogFooter>
            <Button className="rounded-full" onClick={() => setSecrets([])}>
              {t('done')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

function groupOptions(
  options: NonNullable<PanelAction['fields'][number]['options']>
) {
  const groups = new Map<string | null, typeof options>()
  for (const option of options) {
    const key = option.group ?? null
    groups.set(key, [...(groups.get(key) ?? []), option])
  }
  return [...groups.entries()]
}
