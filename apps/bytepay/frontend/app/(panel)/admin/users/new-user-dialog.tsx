'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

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
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Switch } from '@/packages/ui/components/ui/switch'
import { Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { Field, ToggleRow } from '../_components/form-field'
import { createUserAction } from '../manage-actions'

const EMPTY = {
  first_name: '',
  last_name: '',
  email: '',
  password: '',
  email_verified: true,
  send_reset: true,
}

export function NewUserDialog() {
  const t = useTranslations('admin.manage')
  const tUsers = useTranslations('admin.users')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [values, setValues] = useState(EMPTY)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [pending, start] = useTransition()

  const set = <K extends keyof typeof values>(
    key: K,
    value: (typeof values)[K]
  ) => setValues((current) => ({ ...current, [key]: value }))

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await createUserAction({
        first_name: values.first_name.trim(),
        last_name: values.last_name.trim(),
        email: values.email.trim(),
        password: values.password || null,
        email_verified: values.email_verified,
        send_reset: values.send_reset || !values.password,
      })
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      toast.success(t('userCreated'))
      setOpen(false)
      setValues(EMPTY)
      setErrors({})
      router.push(`/admin/users/${result.data.id}`)
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button className="rounded-full">
          <Plus className="size-4" />
          {t('newUser')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('newUser')}</DialogTitle>
          <DialogDescription>{t('newUserHint')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              id="user-first"
              label={tUsers('firstName')}
              error={errors.first_name}
            >
              <Input
                id="user-first"
                value={values.first_name}
                onChange={(event) => set('first_name', event.target.value)}
                className="h-11"
                required
              />
            </Field>
            <Field
              id="user-last"
              label={tUsers('lastName')}
              error={errors.last_name}
            >
              <Input
                id="user-last"
                value={values.last_name}
                onChange={(event) => set('last_name', event.target.value)}
                className="h-11"
                required
              />
            </Field>
          </div>
          <Field id="user-email" label={tUsers('email')} error={errors.email}>
            <Input
              id="user-email"
              type="email"
              value={values.email}
              onChange={(event) => set('email', event.target.value)}
              className="h-11"
              required
            />
          </Field>
          <Field
            id="user-password"
            label={t('password')}
            hint={t('passwordHint')}
            error={errors.password}
          >
            <Input
              id="user-password"
              type="password"
              autoComplete="new-password"
              minLength={8}
              value={values.password}
              onChange={(event) => set('password', event.target.value)}
              className="h-11"
            />
          </Field>
          <div className="grid gap-2">
            <ToggleRow label={tUsers('emailVerified')}>
              <Switch
                checked={values.email_verified}
                onCheckedChange={(on) => set('email_verified', on)}
              />
            </ToggleRow>
            {values.password && (
              <ToggleRow label={t('sendSetupEmail')}>
                <Switch
                  checked={values.send_reset}
                  onCheckedChange={(on) => set('send_reset', on)}
                />
              </ToggleRow>
            )}
          </div>
          <Button
            type="submit"
            className="h-11 rounded-full"
            disabled={pending}
          >
            {pending && <Spinner />}
            {t('createUser')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
