'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { AdminAffiliate } from '@/packages/core/types/admin'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { saveAffiliateAction } from '../content-actions'

export function AffiliateFields({
  affiliate,
  defaultReward,
  canSave,
  onSaved,
}: {
  affiliate: AdminAffiliate | null
  defaultReward: number
  canSave: boolean
  onSaved?: (id: number) => void
}) {
  const t = useTranslations('admin.affiliates')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [email, setEmail] = useState('')
  const [code, setCode] = useState(affiliate?.code ?? '')
  const [reward, setReward] = useState(affiliate?.reward?.toString() ?? '')
  const [enabled, setEnabled] = useState(affiliate?.enabled ?? true)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({ code, reward, enabled })
  const [pending, start] = useTransition()

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveAffiliateAction(affiliate?.id ?? null, {
        ...(affiliate ? {} : { user_email: email.trim() }),
        code: code.trim(),
        reward: reward === '' ? null : Number(reward),
        enabled,
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      setErrors({})
      markSaved()
      toast.success(result.message)
      if (onSaved) onSaved(result.data.id)
      else router.refresh()
    })
  }

  return (
    <form onSubmit={save} className="grid gap-4">
      <fieldset disabled={!canSave} className="grid gap-4">
        {!affiliate && (
          <div className="grid gap-2">
            <Label htmlFor="affiliate-email">{t('customerEmail')}</Label>
            <Input
              id="affiliate-email"
              type="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              className="h-11"
              required
            />
            {errors.user_email && (
              <p className="text-sm text-destructive">{errors.user_email}</p>
            )}
          </div>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid content-start gap-2">
            <Label htmlFor="affiliate-code">{t('code')}</Label>
            <Input
              id="affiliate-code"
              value={code}
              onChange={(event) =>
                setCode(event.target.value.replace(/[^A-Za-z0-9]/g, ''))
              }
              minLength={5}
              maxLength={25}
              className="h-11 font-mono"
              required
            />
            {errors.code ? (
              <p className="text-sm text-destructive">{errors.code}</p>
            ) : (
              <p className="text-xs text-muted-foreground">{t('codeHint')}</p>
            )}
          </div>
          <div className="grid content-start gap-2">
            <Label htmlFor="affiliate-reward">{t('reward')}</Label>
            <div className="relative">
              <Input
                id="affiliate-reward"
                type="number"
                min={0}
                max={100}
                value={reward}
                placeholder={String(defaultReward)}
                onChange={(event) => setReward(event.target.value)}
                className="h-11 pr-8"
              />
              <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-muted-foreground">
                %
              </span>
            </div>
            {errors.reward ? (
              <p className="text-sm text-destructive">{errors.reward}</p>
            ) : (
              <p className="text-xs text-muted-foreground">
                {t('rewardHint', { percent: defaultReward })}
              </p>
            )}
          </div>
        </div>
        <label className="flex items-center justify-between gap-4 rounded-xl border border-border/60 px-4 py-3 text-sm">
          <span>
            <span className="block font-medium">{t('enabled')}</span>
            <span className="text-xs text-muted-foreground">
              {t('enabledHint')}
            </span>
          </span>
          <Switch checked={enabled} onCheckedChange={setEnabled} />
        </label>
      </fieldset>
      {canSave ? (
        <Button
          type="submit"
          className="h-11 rounded-full"
          disabled={pending || (!!affiliate && !dirty)}
        >
          {pending && <Spinner />}
          {affiliate ? tCommon('save') : t('create')}
        </Button>
      ) : (
        <p className="text-sm text-muted-foreground">
          {tCommon('noPermission')}
        </p>
      )}
    </form>
  )
}

export function NewAffiliateDialog({
  defaultReward,
}: {
  defaultReward: number
}) {
  const t = useTranslations('admin.affiliates')
  const router = useRouter()
  const [open, setOpen] = useState(false)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button className="rounded-full">
          <Plus className="size-4" />
          {t('new')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('new')}</DialogTitle>
          <DialogDescription>{t('newHint')}</DialogDescription>
        </DialogHeader>
        <AffiliateFields
          affiliate={null}
          defaultReward={defaultReward}
          canSave
          onSaved={(id) => {
            setOpen(false)
            router.push(`/admin/affiliates/${id}`)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}
