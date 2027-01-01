'use client'

import { useState } from 'react'

import { Check, Copy } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { Button } from '@/packages/ui/components/ui/button'

export function CopyButton({ value }: { value: string }) {
  const t = useTranslations('common')
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      // Clipboard unavailable (e.g. insecure context); the value is still selectable
    }
  }

  return (
    <Button type="button" variant="ghost" size="icon" className="size-8 shrink-0" onClick={copy} aria-label={copied ? t('copied') : t('copy')}>
      {copied ? <Check className="text-emerald-500" /> : <Copy />}
    </Button>
  )
}
