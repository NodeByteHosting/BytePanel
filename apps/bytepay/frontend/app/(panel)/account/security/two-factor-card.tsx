'use client'

import { useActionState, useState, useTransition } from 'react'

import {
  type FormState,
  initialFormState,
} from '@/packages/core/lib/form-state'
import type { TwoFactorSetup } from '@/packages/core/types/api'
import {
  FieldErrorText,
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import {
  InputOTP,
  InputOTPGroup,
  InputOTPSeparator,
  InputOTPSlot,
} from '@/packages/ui/components/ui/input-otp'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { REGEXP_ONLY_DIGITS } from 'input-otp'
import { ShieldCheck, ShieldOff } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import {
  disableTwoFactorAction,
  enableTwoFactorAction,
  startTwoFactorSetupAction,
} from './actions'

export function TwoFactorCard({ enabled }: { enabled: boolean }) {
  const t = useTranslations('security.twoFactor')

  return (
    <SectionCard
      title={t('title')}
      description={t('description')}
      action={enabled ? <DisableDialog /> : <EnableDialog />}
    >
      <div className="flex items-center gap-3">
        {enabled ? (
          <>
            <span className="flex size-10 items-center justify-center rounded-lg bg-emerald-500/10 text-emerald-500">
              <ShieldCheck className="size-5" />
            </span>
            <p className="text-sm">{t('enabled')}</p>
          </>
        ) : (
          <>
            <span className="flex size-10 items-center justify-center rounded-lg bg-amber-500/10 text-amber-500">
              <ShieldOff className="size-5" />
            </span>
            <p className="text-sm text-muted-foreground">{t('disabled')}</p>
          </>
        )}
      </div>
    </SectionCard>
  )
}

function EnableDialog() {
  const t = useTranslations('security.twoFactor')
  const [open, setOpen] = useState(false)
  const [setup, setSetup] = useState<TwoFactorSetup | null>(null)
  const [loading, startLoading] = useTransition()
  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await enableTwoFactorAction(previous, formData)
      if (result.success) {
        toast.success(result.success)
        setOpen(false)
        setSetup(null)
      }
      return result
    },
    initialFormState
  )

  const start = () => {
    startLoading(async () => {
      const result = await startTwoFactorSetupAction()
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setSetup(result.data)
      setOpen(true)
    })
  }

  return (
    <>
      <Button onClick={start} disabled={loading} className="rounded-full">
        {loading && <Spinner />}
        {t('enable')}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t('setupTitle')}</DialogTitle>
            <DialogDescription>{t('setupDescription')}</DialogDescription>
          </DialogHeader>
          {setup && (
            <form action={action} className="grid gap-5">
              <div className="mx-auto rounded-xl bg-white p-3">
                <img src={setup.qr_code} alt={t('qrAlt')} className="size-44" />
              </div>
              <div className="space-y-1.5">
                <p className="text-xs text-muted-foreground">
                  {t('manualEntry')}
                </p>
                <div className="flex items-center gap-2">
                  <code className="min-w-0 flex-1 truncate rounded-md bg-muted/60 px-2.5 py-1.5 font-mono text-sm">
                    {setup.secret}
                  </code>
                  <CopyButton value={setup.secret} />
                </div>
              </div>
              <FormAlert state={{ error: state.error }} />
              <div className="grid justify-center gap-2">
                <InputOTP
                  name="code"
                  maxLength={6}
                  pattern={REGEXP_ONLY_DIGITS}
                  autoComplete="one-time-code"
                  inputMode="numeric"
                  aria-label={t('code')}
                >
                  <InputOTPGroup>
                    {[0, 1, 2].map((i) => (
                      <InputOTPSlot key={i} index={i} className="size-11" />
                    ))}
                  </InputOTPGroup>
                  <InputOTPSeparator />
                  <InputOTPGroup>
                    {[3, 4, 5].map((i) => (
                      <InputOTPSlot key={i} index={i} className="size-11" />
                    ))}
                  </InputOTPGroup>
                </InputOTP>
                <div className="text-center">
                  <FieldErrorText state={state} name="code" />
                </div>
              </div>
              <SubmitButton>{t('confirm')}</SubmitButton>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}

function DisableDialog() {
  const t = useTranslations('security.twoFactor')
  const [open, setOpen] = useState(false)
  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await disableTwoFactorAction(previous, formData)
      if (result.success) {
        toast.success(result.success)
        setOpen(false)
      }
      return result
    },
    initialFormState
  )

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" className="rounded-full">
          {t('disable')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t('disableTitle')}</DialogTitle>
          <DialogDescription>{t('disableDescription')}</DialogDescription>
        </DialogHeader>
        <form action={action} className="grid gap-5">
          <FormAlert state={{ error: state.error }} />
          <TextField
            name="password"
            type="password"
            label={t('password')}
            state={state}
            autoComplete="current-password"
            required
            autoFocus
          />
          <SubmitButton variant="destructive">{t('disable')}</SubmitButton>
        </form>
      </DialogContent>
    </Dialog>
  )
}
