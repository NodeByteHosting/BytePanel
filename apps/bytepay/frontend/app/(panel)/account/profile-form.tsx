'use client'

import { useActionState } from 'react'

import { initialFormState } from '@/packages/core/lib/form-state'
import type { AccountPropertyField, User } from '@/packages/core/types/api'
import { CustomPropertyInput } from '@/packages/ui/components/auth/custom-property-input'
import {
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { useTranslations } from 'next-intl'

import { updateProfileAction } from './actions'

export function ProfileForm({
  user,
  properties,
}: {
  user: User
  properties: AccountPropertyField[]
}) {
  const t = useTranslations()
  const [state, action] = useActionState(updateProfileAction, initialFormState)

  return (
    <section className="rounded-xl border border-border/60 bg-card/60">
      <div className="border-b border-border/60 px-6 py-4">
        <h2 className="font-semibold">{t('account.profile.title')}</h2>
        <p className="text-sm text-muted-foreground">
          {t('account.profile.description')}
        </p>
      </div>
      <form action={action} className="grid gap-5 p-6">
        <FormAlert state={state} />

        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            name="first_name"
            label={t('common.firstName')}
            state={state}
            defaultValue={user.first_name}
            autoComplete="given-name"
            required
          />
          <TextField
            name="last_name"
            label={t('common.lastName')}
            state={state}
            defaultValue={user.last_name}
            autoComplete="family-name"
            required
          />
        </div>
        <TextField
          name="email"
          type="email"
          label={t('common.email')}
          state={state}
          defaultValue={user.email}
          autoComplete="email"
          hint={t('account.profile.emailChange')}
          required
        />

        {properties.length > 0 && (
          <div className="grid gap-5 sm:grid-cols-2">
            {properties.map((property) => (
              <CustomPropertyInput
                key={property.key}
                property={property}
                state={state}
                value={property.value}
                disabled={!property.editable}
                hint={
                  !property.editable ? t('account.profile.locked') : undefined
                }
              />
            ))}
          </div>
        )}

        <div className="flex justify-end">
          <SubmitButton className="w-auto px-8">
            {t('common.save')}
          </SubmitButton>
        </div>
      </form>
    </section>
  )
}
