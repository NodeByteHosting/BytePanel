'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type {
  AdminTicketDetail,
  AdminTicketOptions,
} from '@/packages/core/types/admin'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { updateTicketAction } from '../../actions'

const NONE = 'none'

export function TicketControls({
  ticket,
  options,
}: {
  ticket: AdminTicketDetail
  options: AdminTicketOptions
}) {
  const t = useTranslations('admin.tickets')
  const tStatus = useTranslations('tickets.status')
  const tPriority = useTranslations('tickets.priority')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [pending, startTransition] = useTransition()

  const departments =
    ticket.department && !options.departments.includes(ticket.department)
      ? [...options.departments, ticket.department]
      : options.departments

  const update = (changes: Parameters<typeof updateTicketAction>[1]) =>
    startTransition(async () => {
      const result = await updateTicketAction(ticket.id, changes)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(tCommon('saved'))
      router.refresh()
    })

  const field = (
    id: string,
    label: string,
    value: string,
    items: { value: string; label: string }[],
    onChange: (value: string) => void
  ) => (
    <div className="grid gap-1.5">
      <Label
        htmlFor={id}
        className="text-xs uppercase tracking-wide text-muted-foreground"
      >
        {label}
      </Label>
      <Select
        value={value}
        onValueChange={onChange}
        disabled={pending || !ticket.can_update}
      >
        <SelectTrigger id={id} className="h-10 w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {items.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  )

  return (
    <div className="grid gap-4">
      {field(
        'status',
        t('status'),
        ticket.status,
        options.statuses.map((value) => ({ value, label: tStatus(value) })),
        (status) => update({ status })
      )}
      {field(
        'priority',
        t('priority'),
        ticket.priority,
        options.priorities.map((value) => ({ value, label: tPriority(value) })),
        (priority) => update({ priority })
      )}
      {departments.length > 0 &&
        field(
          'department',
          t('department'),
          ticket.department ?? NONE,
          [
            { value: NONE, label: tCommon('none') },
            ...departments.map((value) => ({ value, label: value })),
          ],
          (department) =>
            update({ department: department === NONE ? null : department })
        )}
      {field(
        'assignee',
        t('assignee'),
        ticket.assigned_to ? String(ticket.assigned_to.id) : NONE,
        [
          { value: NONE, label: t('nobody') },
          ...options.staff.map((user) => ({
            value: String(user.id),
            label: user.name,
          })),
        ],
        (assignee) =>
          update({ assigned_to: assignee === NONE ? null : Number(assignee) })
      )}
    </div>
  )
}
