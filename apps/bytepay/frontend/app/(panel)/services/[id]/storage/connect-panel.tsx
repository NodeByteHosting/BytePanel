'use client'

import { useState } from 'react'

import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Info } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

import { useStorage } from './storage-context'

const TOOLS = ['rclone', 'aws', 'env'] as const

export function ConnectPanel() {
  const t = useTranslations('storage.connect')
  const { overview, capabilities } = useStorage()
  const usable = overview.keys.filter((key) => key.enabled && !key.expired)
  const [tool, setTool] = useState<(typeof TOOLS)[number]>('rclone')
  const [selected, setSelected] = useState(usable[0]?.accessKey ?? '')
  const key =
    overview.keys.find((entry) => entry.accessKey === selected) ?? usable[0]
  const accessKey = key?.accessKey ?? 'YOUR_ACCESS_KEY'
  const secretKey = key?.secretKey ?? 'YOUR_SECRET_KEY'

  const snippets: Record<(typeof TOOLS)[number], string> = {
    rclone: [
      '[nodebyte]',
      'type = s3',
      'provider = Other',
      `endpoint = ${overview.endpoint}`,
      `access_key_id = ${accessKey}`,
      `secret_access_key = ${secretKey}`,
      `region = ${overview.region}`,
      'force_path_style = true',
      '',
      `# rclone copy ./my-folder nodebyte:${overview.bucket}/my-folder`,
    ].join('\n'),
    aws: [
      `export AWS_ACCESS_KEY_ID=${accessKey}`,
      `export AWS_SECRET_ACCESS_KEY=${secretKey}`,
      `export AWS_DEFAULT_REGION=${overview.region}`,
      '',
      `aws s3 ls s3://${overview.bucket} --endpoint-url ${overview.endpoint}`,
      `aws s3 sync ./my-folder s3://${overview.bucket}/my-folder --endpoint-url ${overview.endpoint}`,
    ].join('\n'),
    env: [
      `S3_ENDPOINT=${overview.endpoint}`,
      `S3_REGION=${overview.region}`,
      `S3_BUCKET=${overview.bucket}`,
      `S3_ACCESS_KEY_ID=${accessKey}`,
      `S3_SECRET_ACCESS_KEY=${secretKey}`,
      'S3_FORCE_PATH_STYLE=true',
    ].join('\n'),
  }

  return (
    <div className="grid gap-4">
      <dl className="grid gap-2 sm:grid-cols-3">
        {[
          { label: t('endpoint'), value: overview.endpoint },
          { label: t('bucket'), value: overview.bucket },
          { label: t('region'), value: overview.region },
        ].map((row) => (
          <div
            key={row.label}
            className="flex min-w-0 items-center gap-2 rounded-xl border border-border/60 bg-card/60 py-1 pl-3 pr-1"
          >
            <div className="min-w-0 flex-1">
              <dt className="text-xs text-muted-foreground">{row.label}</dt>
              <dd className="truncate font-mono text-sm">{row.value}</dd>
            </div>
            <CopyButton value={row.value} />
          </div>
        ))}
      </dl>

      {!capabilities.keys ? (
        <p className="flex items-start gap-2 rounded-xl border border-border/60 bg-muted/40 px-4 py-3 text-sm">
          <Info className="mt-0.5 size-4 shrink-0 text-primary" />
          {t('noKeys')}
        </p>
      ) : (
        <section className="grid gap-3 rounded-xl border border-border/60 bg-card/60 p-4">
          <div className="flex flex-wrap items-center gap-2">
            <div className="flex rounded-full bg-muted/60 p-0.5 text-xs font-medium">
              {TOOLS.map((entry) => (
                <button
                  key={entry}
                  type="button"
                  onClick={() => setTool(entry)}
                  className={cn(
                    'rounded-full px-3 py-1 transition-colors',
                    tool === entry
                      ? 'bg-background text-foreground shadow-sm'
                      : 'text-muted-foreground hover:text-foreground'
                  )}
                >
                  {t(`tools.${entry}`)}
                </button>
              ))}
            </div>
            {overview.keys.length > 1 && (
              <Select value={key?.accessKey ?? ''} onValueChange={setSelected}>
                <SelectTrigger
                  className="ml-auto h-8 w-auto min-w-40 text-xs"
                  aria-label={t('key')}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {overview.keys.map((entry) => (
                    <SelectItem key={entry.accessKey} value={entry.accessKey}>
                      {entry.name || entry.accessKey}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          </div>
          <div className="relative">
            <pre className="overflow-x-auto rounded-lg bg-muted/60 p-3 pr-12 font-mono text-xs leading-relaxed">
              {snippets[tool]}
            </pre>
            <div className="absolute right-1 top-1">
              <CopyButton value={snippets[tool]} />
            </div>
          </div>
          {!key && (
            <p className="text-xs text-muted-foreground">
              {t('createKeyFirst')}
            </p>
          )}
        </section>
      )}
    </div>
  )
}
