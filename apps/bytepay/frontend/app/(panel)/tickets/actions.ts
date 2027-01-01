'use server'

import { revalidatePath } from 'next/cache'
import { redirect } from 'next/navigation'

import type { FormState } from '@/packages/core/lib/form-state'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { backend } from '@/packages/core/lib/server/backend'
import type { ApiResponse, TicketDetail } from '@/packages/core/types/api'

function withAttachments(
  formData: FormData,
  fields: Record<string, string>
): FormData {
  const body = new FormData()
  for (const [key, value] of Object.entries(fields))
    if (value) body.append(key, value)
  for (const file of formData.getAll('attachments')) {
    if (file instanceof File && file.size > 0)
      body.append('attachments[]', file, file.name)
  }
  return body
}

function mergeAttachmentErrors(state: FormState): FormState {
  if (!state.fieldErrors) return state
  const fieldErrors = { ...state.fieldErrors }
  for (const key of Object.keys(fieldErrors)) {
    if (key.startsWith('attachments.')) {
      fieldErrors.attachments ??= fieldErrors[key]
      delete fieldErrors[key]
    }
  }
  return { ...state, fieldErrors }
}

export async function createTicketAction(
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    subject: field(formData, 'subject'),
    message: field(formData, 'message'),
    department: field(formData, 'department'),
    priority: field(formData, 'priority'),
    service_id: field(formData, 'service_id'),
  }

  let ticket: TicketDetail
  try {
    const response = await backend<ApiResponse<TicketDetail>>('tickets', {
      method: 'POST',
      body: withAttachments(formData, {
        ...values,
        service_id: values.service_id === 'none' ? '' : values.service_id,
      }),
    })
    ticket = response.data
  } catch (error) {
    return mergeAttachmentErrors(await toFormState(error, values))
  }

  redirect(`/tickets/${ticket.id}`)
}

export async function replyTicketAction(
  ticketId: number,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const message = field(formData, 'message')

  try {
    await backend(`tickets/${ticketId}/messages`, {
      method: 'POST',
      body: withAttachments(formData, { message }),
    })
  } catch (error) {
    return mergeAttachmentErrors(await toFormState(error, { message }))
  }

  revalidatePath(`/tickets/${ticketId}`)
  return { success: 'sent' }
}

export async function closeTicketAction(ticketId: number) {
  await backend(`tickets/${ticketId}/close`, { method: 'POST' })
  revalidatePath(`/tickets/${ticketId}`)
  revalidatePath('/tickets')
}
