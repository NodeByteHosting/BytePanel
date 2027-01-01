'use client'

import { useRef, useState, useTransition } from 'react'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import {
  Bold,
  Code,
  Heading2,
  Heading3,
  Italic,
  Link2,
  List,
  ListOrdered,
  type LucideIcon,
  Quote,
} from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

import { previewContentAction } from '../content-actions'

const PREVIEW_STYLES = `
  :root { color-scheme: light dark; }
  body { margin: 0; padding: 20px; font: 15px/1.7 ui-sans-serif, system-ui, sans-serif; color: CanvasText; background: Canvas; overflow-wrap: anywhere; }
  h1, h2, h3, h4 { line-height: 1.3; margin: 1.4em 0 .5em; }
  img, video { max-width: 100%; height: auto; border-radius: 8px; }
  pre { padding: 12px 14px; border-radius: 8px; overflow-x: auto; background: color-mix(in srgb, CanvasText 8%, Canvas); }
  code { font: 13px ui-monospace, monospace; }
  blockquote { margin: 1em 0; padding-left: 1em; border-left: 3px solid #12a4c3; opacity: .85; }
  a { color: #12a4c3; }
  table { border-collapse: collapse; } td, th { border: 1px solid color-mix(in srgb, CanvasText 20%, Canvas); padding: 6px 10px; }
`

const HTML_START = /^\s*<(?:!--|[a-z][a-z0-9]*\b[^>]*>)/i

type Syntax = { before: string; after: string; block?: boolean }
type Tool = {
  key: string
  icon: LucideIcon
  markdown: Syntax
  html: Syntax
}

const TOOLS: Tool[] = [
  {
    key: 'heading',
    icon: Heading2,
    markdown: { before: '## ', after: '', block: true },
    html: { before: '<h2>', after: '</h2>', block: true },
  },
  {
    key: 'subheading',
    icon: Heading3,
    markdown: { before: '### ', after: '', block: true },
    html: { before: '<h3>', after: '</h3>', block: true },
  },
  {
    key: 'bold',
    icon: Bold,
    markdown: { before: '**', after: '**' },
    html: { before: '<strong>', after: '</strong>' },
  },
  {
    key: 'italic',
    icon: Italic,
    markdown: { before: '_', after: '_' },
    html: { before: '<em>', after: '</em>' },
  },
  {
    key: 'link',
    icon: Link2,
    markdown: { before: '[', after: '](https://)' },
    html: { before: '<a href="https://">', after: '</a>' },
  },
  {
    key: 'bullets',
    icon: List,
    markdown: { before: '- ', after: '', block: true },
    html: { before: '<ul>\n  <li>', after: '</li>\n</ul>', block: true },
  },
  {
    key: 'numbered',
    icon: ListOrdered,
    markdown: { before: '1. ', after: '', block: true },
    html: { before: '<ol>\n  <li>', after: '</li>\n</ol>', block: true },
  },
  {
    key: 'quote',
    icon: Quote,
    markdown: { before: '> ', after: '', block: true },
    html: { before: '<blockquote>', after: '</blockquote>', block: true },
  },
  {
    key: 'code',
    icon: Code,
    markdown: { before: '```\n', after: '\n```', block: true },
    html: { before: '<pre><code>', after: '</code></pre>', block: true },
  },
]

export function ContentEditor({
  id,
  value,
  onChange,
  rows = 18,
  invalid,
  compact = false,
}: {
  id: string
  value: string
  onChange: (value: string) => void
  rows?: number
  invalid?: boolean
  compact?: boolean
}) {
  const t = useTranslations('admin.content.editor')
  const ref = useRef<HTMLTextAreaElement>(null)
  const [mode, setMode] = useState<'write' | 'preview'>('write')
  const [preview, setPreview] = useState('')
  const [loading, startLoading] = useTransition()

  const format =
    value.trim() === '' || !HTML_START.test(value) ? 'markdown' : 'html'

  const apply = (tool: Tool) => {
    const area = ref.current
    if (!area) return
    const syntax = tool[format]
    const { selectionStart: start, selectionEnd: end } = area
    const selected = value.slice(start, end)
    const lead =
      syntax.block && start > 0 && value[start - 1] !== '\n' ? '\n' : ''
    const next = `${value.slice(0, start)}${lead}${syntax.before}${selected}${syntax.after}${value.slice(end)}`
    onChange(next)
    const cursor = start + lead.length + syntax.before.length
    requestAnimationFrame(() => {
      area.focus()
      area.setSelectionRange(cursor, cursor + selected.length)
    })
  }

  const show = (next: 'write' | 'preview') => {
    setMode(next)
    if (next !== 'preview') return
    startLoading(async () => {
      const result = await previewContentAction(value)
      setPreview(result.ok ? result.data.html : '')
    })
  }

  return (
    <div
      className={cn(
        'min-w-0 overflow-hidden rounded-xl border border-input bg-background',
        invalid && 'border-destructive'
      )}
    >
      <div className="flex flex-wrap items-center gap-1 border-b border-border/60 bg-muted/30 px-2 py-1.5">
        <div className="flex rounded-full bg-muted/60 p-0.5 text-xs font-medium">
          {(['write', 'preview'] as const).map((entry) => (
            <button
              key={entry}
              type="button"
              onClick={() => show(entry)}
              className={cn(
                'rounded-full px-3 py-1 transition-colors',
                mode === entry
                  ? 'bg-background text-foreground shadow-sm'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t(entry)}
            </button>
          ))}
        </div>
        <span
          className="rounded-full border border-border/60 px-2 py-0.5 text-[11px] font-medium text-muted-foreground"
          title={t('formatHint')}
        >
          {t(`formats.${format}`)}
        </span>
        {mode === 'write' && (
          <div className="ml-auto flex flex-wrap gap-0.5">
            {TOOLS.map((tool) => (
              <Button
                key={tool.key}
                type="button"
                variant="ghost"
                size="icon"
                className="size-8 text-muted-foreground"
                title={t(tool.key)}
                aria-label={t(tool.key)}
                onClick={() => apply(tool)}
              >
                <tool.icon className="size-4" />
              </Button>
            ))}
          </div>
        )}
      </div>
      {mode === 'write' ? (
        <Textarea
          ref={ref}
          id={id}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          rows={rows}
          spellCheck
          className={cn(
            'rounded-none border-0 font-mono text-xs leading-relaxed shadow-none focus-visible:ring-0',
            compact ? 'min-h-32' : 'min-h-64'
          )}
        />
      ) : loading ? (
        <div
          className={cn(
            'flex items-center justify-center',
            compact ? 'h-48' : 'h-[28rem]'
          )}
        >
          <Spinner />
        </div>
      ) : (
        <iframe
          title={t('preview')}
          sandbox=""
          srcDoc={`<!doctype html><html><head><meta charset="utf-8"><style>${PREVIEW_STYLES}</style></head><body>${preview}</body></html>`}
          className={cn(
            'block w-full bg-background',
            compact ? 'h-48' : 'h-[28rem]'
          )}
        />
      )}
    </div>
  )
}
