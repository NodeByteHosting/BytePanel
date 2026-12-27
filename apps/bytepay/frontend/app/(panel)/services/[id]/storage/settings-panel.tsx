'use client'

import { useState, useTransition } from 'react'

import type { StorageSettings } from '@/packages/core/types/api'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { Plus, ShieldOff, Trash2 } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import type { StorageOperation } from './actions'
import { ConfirmDialog } from './file-dialogs'
import { useStorage } from './storage-context'

function Section({
  title,
  hint,
  children,
}: {
  title: string
  hint: string
  children: React.ReactNode
}) {
  return (
    <section className="grid gap-4 rounded-xl border border-border/60 bg-card/60 p-4 sm:p-5">
      <div>
        <h3 className="font-semibold">{title}</h3>
        <p className="text-sm text-muted-foreground">{hint}</p>
      </div>
      {children}
    </section>
  )
}

export function SettingsPanel() {
  const t = useTranslations('storage.settings')
  const { overview, capabilities, call, setOverview } = useStorage()
  const settings = overview.settings
  const [versioning, setVersioning] = useState(
    settings.versioning === 'Enabled'
  )
  const [noncurrent, setNoncurrent] = useState(
    settings.noncurrent_days?.toString() ?? ''
  )
  const [prefixes, setPrefixes] = useState(settings.public_prefixes.join('\n'))
  const [rules, setRules] = useState(
    settings.expire_rules.map((rule) => ({ ...rule, days: String(rule.days) }))
  )
  const [origins, setOrigins] = useState(settings.cors.origins.join('\n'))
  const [methods, setMethods] = useState(new Set(settings.cors.methods))
  const [saving, setSaving] = useState<string | null>(null)
  const [revoking, setRevoking] = useState(false)
  const [, start] = useTransition()

  const lines = (value: string) =>
    value
      .split(/[\n,]+/)
      .map((line) => line.trim())
      .filter(Boolean)

  const save = (
    section: string,
    operation: StorageOperation,
    payload: Record<string, unknown>
  ) =>
    start(async () => {
      setSaving(section)
      const result = await call<StorageSettings>(operation, payload)
      setSaving(null)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('saved'))
      setOverview((current) => ({ ...current, settings: result.data }))
    })

  const revoke = () =>
    start(async () => {
      setSaving('revoke')
      const result = await call('revokeShares')
      setSaving(null)
      setRevoking(false)
      if (result.ok) toast.success(t('revoked'))
      else toast.error(result.error)
    })

  const button = (section: string, onClick: () => void) => (
    <Button
      className="justify-self-start rounded-full"
      onClick={onClick}
      disabled={saving !== null}
    >
      {saving === section && <Spinner />}
      {t('save')}
    </Button>
  )

  return (
    <div className="grid gap-4">
      {capabilities.versioning && (
        <Section title={t('versioningTitle')} hint={t('versioningHint')}>
          <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
            <span className="font-medium">{t('versioningOn')}</span>
            <Switch checked={versioning} onCheckedChange={setVersioning} />
          </label>
          {versioning && capabilities.lifecycle && (
            <div className="grid gap-2 sm:max-w-xs">
              <Label htmlFor="noncurrent">{t('noncurrent')}</Label>
              <Input
                id="noncurrent"
                type="number"
                min={1}
                max={3650}
                value={noncurrent}
                placeholder={t('forever')}
                onChange={(event) => setNoncurrent(event.target.value)}
                className="h-10"
              />
            </div>
          )}
          {button('versioning', () =>
            save('versioning', 'versioning', {
              enabled: versioning,
              noncurrentDays: noncurrent === '' ? null : Number(noncurrent),
            })
          )}
        </Section>
      )}

      {capabilities.public && (
        <Section
          title={t('publicTitle')}
          hint={
            settings.public_allowed
              ? t('publicHint', { max: overview.limits.public_folders })
              : t('publicUnavailable')
          }
        >
          {settings.public_allowed && (
            <>
              <Textarea
                value={prefixes}
                onChange={(event) => setPrefixes(event.target.value)}
                rows={3}
                placeholder={'downloads/\nassets/'}
                className="font-mono text-xs"
              />
              {button('public', () =>
                save('public', 'public', { prefixes: lines(prefixes) })
              )}
            </>
          )}
        </Section>
      )}

      {capabilities.lifecycle && (
        <Section title={t('lifecycleTitle')} hint={t('lifecycleHint')}>
          <div className="grid gap-2">
            {rules.map((rule, index) => (
              <div key={index} className="flex flex-wrap items-center gap-2">
                <Input
                  value={rule.prefix}
                  placeholder={t('wholeBucket')}
                  onChange={(event) =>
                    setRules(
                      rules.map((entry, position) =>
                        position === index
                          ? { ...entry, prefix: event.target.value }
                          : entry
                      )
                    )
                  }
                  className="h-10 min-w-0 flex-1 basis-40 font-mono text-sm"
                  aria-label={t('folder')}
                />
                <Input
                  type="number"
                  min={1}
                  max={3650}
                  value={rule.days}
                  onChange={(event) =>
                    setRules(
                      rules.map((entry, position) =>
                        position === index
                          ? { ...entry, days: event.target.value }
                          : entry
                      )
                    )
                  }
                  className="h-10 w-24"
                  aria-label={t('afterDays')}
                />
                <span className="text-sm text-muted-foreground">
                  {t('daysLabel')}
                </span>
                <Button
                  variant="ghost"
                  size="icon"
                  className="size-10 text-muted-foreground"
                  aria-label={t('remove')}
                  onClick={() =>
                    setRules(rules.filter((_, position) => position !== index))
                  }
                >
                  <Trash2 className="size-4" />
                </Button>
              </div>
            ))}
            {rules.length < overview.limits.expire_rules && (
              <Button
                variant="outline"
                size="sm"
                className="justify-self-start rounded-full"
                onClick={() => setRules([...rules, { prefix: '', days: '30' }])}
              >
                <Plus className="size-3.5" />
                {t('addRule')}
              </Button>
            )}
          </div>
          {button('lifecycle', () =>
            save('lifecycle', 'lifecycle', {
              rules: rules.map((rule) => ({
                prefix: rule.prefix.trim(),
                days: Number(rule.days),
              })),
            })
          )}
        </Section>
      )}

      {capabilities.cors && (
        <Section title={t('corsTitle')} hint={t('corsHint')}>
          <Textarea
            value={origins}
            onChange={(event) => setOrigins(event.target.value)}
            rows={3}
            placeholder="https://example.com"
            className="font-mono text-xs"
          />
          <div className="flex flex-wrap gap-2">
            {overview.limits.cors_methods.map((method) => (
              <label
                key={method}
                className="flex items-center gap-2 rounded-full border border-border/60 px-3 py-1.5 text-sm"
              >
                <Checkbox
                  checked={methods.has(method)}
                  onCheckedChange={(on) => {
                    const next = new Set(methods)
                    if (on === true) next.add(method)
                    else next.delete(method)
                    setMethods(next)
                  }}
                />
                {method}
              </label>
            ))}
          </div>
          {button('cors', () =>
            save('cors', 'cors', {
              origins: lines(origins),
              methods: [...methods],
            })
          )}
        </Section>
      )}

      {capabilities.share_revoke && (
        <Section title={t('revokeTitle')} hint={t('revokeHint')}>
          <Button
            variant="outline"
            className="justify-self-start rounded-full text-destructive"
            onClick={() => setRevoking(true)}
            disabled={saving !== null}
          >
            <ShieldOff className="size-4" />
            {t('revoke')}
          </Button>
          <ConfirmDialog
            open={revoking}
            title={t('revokeTitle')}
            description={t('revokeConfirm')}
            confirm={t('revoke')}
            busy={saving === 'revoke'}
            onClose={() => setRevoking(false)}
            onConfirm={revoke}
          />
        </Section>
      )}
    </div>
  )
}
