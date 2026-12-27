'use client'

import { useActionState } from 'react'

import { initialFormState } from '@/packages/core/lib/form-state'
import type { TicketOptions } from '@/packages/core/types/api'
import {
  FieldErrorText,
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { AttachmentInput } from '@/packages/ui/components/panel/attachment-input'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { useTranslations } from 'next-intl'

import { createTicketAction } from '../actions'

export function NewTicketForm({
  options,
  serviceId,
}: {
  options: TicketOptions
  serviceId: number | null
}) {
  const t = useTranslations('tickets')
  const [state, action] = useActionState(createTicketAction, initialFormState)
  const preselectedService =
    serviceId && options.services.some((s) => s.id === serviceId)
      ? String(serviceId)
      : 'none'

  return (
    <form
      action={action}
      className="grid gap-5 rounded-xl border border-border/60 bg-card/60 p-6"
    >
      <FormAlert state={{ error: state.error }} />

      <TextField
        name="subject"
        label={t('form.subject')}
        state={state}
        maxLength={255}
        required
        autoFocus
      />

      <div className="grid gap-5 sm:grid-cols-3">
        {options.departments.length > 0 && (
          <div className="grid gap-2">
            <Label htmlFor="department">{t('form.department')}</Label>
            <Select
              name="department"
              defaultValue={state.values?.department || options.departments[0]}
              required
            >
              <SelectTrigger id="department" className="h-11 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {options.departments.map((department) => (
                  <SelectItem key={department} value={department}>
                    {department}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <FieldErrorText state={state} name="department" />
          </div>
        )}
        <div className="grid gap-2">
          <Label htmlFor="priority">{t('form.priority')}</Label>
          <Select
            name="priority"
            defaultValue={state.values?.priority || 'medium'}
            required
          >
            <SelectTrigger id="priority" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {options.priorities.map((priority) => (
                <SelectItem key={priority} value={priority}>
                  {t(`priority.${priority}`)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <FieldErrorText state={state} name="priority" />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="service_id">{t('form.service')}</Label>
          <Select
            name="service_id"
            defaultValue={state.values?.service_id || preselectedService}
          >
            <SelectTrigger id="service_id" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="none">{t('form.noService')}</SelectItem>
              {options.services.map((service) => (
                <SelectItem key={service.id} value={String(service.id)}>
                  {service.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <FieldErrorText state={state} name="service_id" />
        </div>
      </div>

      <div className="grid gap-2">
        <Label htmlFor="message">{t('form.message')}</Label>
        <Textarea
          id="message"
          name="message"
          rows={8}
          defaultValue={state.values?.message}
          placeholder={t('form.messagePlaceholder')}
          required
          className="min-h-40"
        />
        <p className="text-xs text-muted-foreground">{t('form.markdown')}</p>
        <FieldErrorText state={state} name="message" />
      </div>

      <AttachmentInput
        max={options.max_attachments}
        maxKb={options.max_attachment_kb}
        error={state.fieldErrors?.attachments}
      />

      <div className="flex justify-end">
        <SubmitButton className="w-auto px-8">{t('form.submit')}</SubmitButton>
      </div>
    </form>
  )
}
