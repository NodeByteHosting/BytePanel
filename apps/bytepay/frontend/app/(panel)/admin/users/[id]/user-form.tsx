'use client'

import { useActionState } from 'react'

import { useFormDirty } from '@/packages/core/hooks/use-dirty'
import { initialFormState } from '@/packages/core/lib/form-state'
import type { AdminUserDetail } from '@/packages/core/types/admin'
import {
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { useTranslations } from 'next-intl'

import { updateUserAction } from '../../actions'

export function UserForm({
  user,
  canUpdate,
  isSelf,
}: {
  user: AdminUserDetail
  canUpdate: boolean
  isSelf: boolean
}) {
  const t = useTranslations('admin.users')
  const tCommon = useTranslations('admin.common')
  const [state, action] = useActionState(
    updateUserAction.bind(null, user.id),
    initialFormState
  )
  const { dirty, formProps } = useFormDirty(state)

  return (
    <form action={action} {...formProps} className="grid gap-5">
      <FormAlert state={state} />
      <fieldset
        disabled={!canUpdate}
        className="grid gap-5 disabled:opacity-70"
      >
        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            name="first_name"
            label={t('firstName')}
            state={state}
            defaultValue={user.first_name}
            required
          />
          <TextField
            name="last_name"
            label={t('lastName')}
            state={state}
            defaultValue={user.last_name}
            required
          />
        </div>
        <TextField
          name="email"
          type="email"
          label={t('email')}
          state={state}
          defaultValue={user.email}
          required
        />

        <div className="flex items-center gap-2">
          <Checkbox
            id="email_verified"
            name="email_verified"
            defaultChecked={user.email_verified}
          />
          <Label htmlFor="email_verified" className="font-normal">
            {t('emailVerified')}
          </Label>
        </div>

        {user.roles && !isSelf && (
          <div className="grid gap-2">
            <Label htmlFor="role_id">{t('role')}</Label>
            <Select
              name="role_id"
              defaultValue={user.role ? String(user.role.id) : 'none'}
            >
              <SelectTrigger id="role_id" className="h-11 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="none">{t('noRole')}</SelectItem>
                {user.roles.map((role) => (
                  <SelectItem key={role.id} value={String(role.id)}>
                    {role.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {state.fieldErrors?.role_id && (
              <p className="text-sm text-destructive">
                {state.fieldErrors.role_id}
              </p>
            )}
          </div>
        )}
      </fieldset>
      {canUpdate ? (
        <SubmitButton
          className="sm:w-auto sm:justify-self-end sm:px-8"
          disabled={!dirty}
        >
          {tCommon('save')}
        </SubmitButton>
      ) : (
        <p className="text-sm text-muted-foreground">
          {tCommon('noPermission')}
        </p>
      )}
    </form>
  )
}
