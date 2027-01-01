'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type {
  AdminTicketOptions,
  AdminUserRef,
  AdminUserService,
} from '@/packages/core/types/admin'
import { AttachmentInput } from '@/packages/ui/components/panel/attachment-input'
import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { Field } from '../../_components/form-field'
import { UserPicker } from '../../_components/user-picker'
import { createTicketAction, invoiceOptionsAction } from '../../manage-actions'

const NONE = 'none'

export function NewTicketForm({
  options,
  customer,
  services: initialServices,
}: {
  options: AdminTicketOptions
  customer: AdminUserRef | null
  services: AdminUserService[]
}) {
  const t = useTranslations('admin.manage')
  const tTickets = useTranslations('admin.tickets')
  const tPriority = useTranslations('tickets.priority')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [user, setUser] = useState<AdminUserRef | null>(customer)
  const [services, setServices] = useState(initialServices)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [pending, start] = useTransition()

  const pickUser = async (next: AdminUserRef | null) => {
    setUser(next)
    setServices([])
    if (!next) return
    const fresh = await invoiceOptionsAction(next.id)
    if (fresh) setServices(fresh.services)
  }

  const submit = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!user) {
      setErrors({ user_id: t('customerRequired') })
      return
    }
    const formData = new FormData(event.currentTarget)
    formData.set('user_id', String(user.id))
    start(async () => {
      const result = await createTicketAction(formData)
      if (!result.ok) {
        setErrors(result.fieldErrors)
        if (result.error) toast.error(result.error)
        return
      }
      toast.success(t('ticketCreated'))
      router.push(`/admin/tickets/${result.data.id}`)
    })
  }

  return (
    <form onSubmit={submit} className="grid gap-5">
      <Field id="ticket-user" label={t('customer')} error={errors.user_id}>
        <UserPicker id="ticket-user" value={user} onChange={pickUser} />
      </Field>
      <Field id="ticket-subject" label={t('subject')} error={errors.subject}>
        <Input id="ticket-subject" name="subject" className="h-11" required />
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          id="ticket-priority"
          label={tTickets('priority')}
          error={errors.priority}
        >
          <Select name="priority" defaultValue="medium">
            <SelectTrigger id="ticket-priority" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {options.priorities.map((priority) => (
                <SelectItem key={priority} value={priority}>
                  {tPriority(priority)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field
          id="ticket-department"
          label={tTickets('department')}
          error={errors.department}
        >
          <Select name="department" defaultValue={NONE}>
            <SelectTrigger id="ticket-department" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={NONE}>{tCommon('none')}</SelectItem>
              {options.departments.map((department) => (
                <SelectItem key={department} value={department}>
                  {department}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field
          id="ticket-service"
          label={tTickets('service')}
          error={errors.service_id}
        >
          <Select
            key={user?.id ?? 0}
            name="service_id"
            defaultValue={NONE}
            disabled={services.length === 0}
          >
            <SelectTrigger id="ticket-service" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={NONE}>{tCommon('none')}</SelectItem>
              {services.map((service) => (
                <SelectItem key={service.id} value={String(service.id)}>
                  #{service.id} · {service.name ?? tCommon('none')}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field
          id="ticket-assignee"
          label={tTickets('assignee')}
          error={errors.assigned_to}
        >
          <Select name="assigned_to" defaultValue={NONE}>
            <SelectTrigger id="ticket-assignee" className="h-11 w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={NONE}>{tTickets('nobody')}</SelectItem>
              {options.staff.map((member) => (
                <SelectItem key={member.id} value={String(member.id)}>
                  {member.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      </div>
      <Field id="ticket-message" label={t('message')} error={errors.message}>
        <Textarea
          id="ticket-message"
          name="message"
          rows={8}
          placeholder={tTickets('replyPlaceholder')}
          required
        />
      </Field>
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <AttachmentInput max={5} maxKb={10240} error={errors.attachments} />
        <Button
          type="submit"
          className="h-11 shrink-0 rounded-full sm:px-8"
          disabled={pending}
        >
          {pending && <Spinner />}
          {t('openTicket')}
        </Button>
      </div>
    </form>
  )
}
