'use server'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type {
  ApiResponse,
  PanelActionResult,
  PowerSignal,
  ServicePanel,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

type Failure = {
  ok: false
  error: string
  fieldErrors?: Record<string, string>
}

async function failure(error: unknown): Promise<Failure> {
  if (error instanceof BackendError && error.isValidation) {
    const fieldErrors = Object.fromEntries(
      Object.entries(error.errors).map(([key, messages]) => [
        key.replace(/^input\./, ''),
        messages[0],
      ])
    )
    return {
      ok: false,
      error: Object.values(fieldErrors)[0] ?? error.message,
      fieldErrors,
    }
  }
  if (
    error instanceof BackendError &&
    error.status < 500 &&
    !error.isUnauthenticated
  )
    return { ok: false, error: error.message }
  if (
    error instanceof BackendError &&
    error.status >= 500 &&
    error.status !== 503
  )
    return { ok: false, error: error.message }
  return { ok: false, error: (await getTranslations('errors'))('unavailable') }
}

export async function getServicePanelAction(
  serviceId: number
): Promise<{ ok: true; data: ServicePanel } | Failure> {
  try {
    const { data } = await backend<ApiResponse<ServicePanel>>(
      `services/${serviceId}/panel`
    )
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

export async function sendPowerSignalAction(
  serviceId: number,
  signal: PowerSignal
): Promise<{ ok: true } | Failure> {
  try {
    await backend(`services/${serviceId}/panel/power`, {
      method: 'POST',
      body: { signal },
    })
    return { ok: true }
  } catch (error) {
    return failure(error)
  }
}

export async function runPanelAction(
  serviceId: number,
  action: string,
  input: Record<string, string>
): Promise<{ ok: true; data: PanelActionResult } | Failure> {
  try {
    const { data } = await backend<ApiResponse<PanelActionResult>>(
      `services/${serviceId}/panel/actions/${encodeURIComponent(action)}`,
      {
        method: 'POST',
        body: { input },
      }
    )
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

interface ConsoleSession {
  type: 'terminal' | 'vnc'
  socket: string
  token: string
  password: string | null
}

export async function getConsoleTokenAction(
  serviceId: number
): Promise<{ ok: true; data: ConsoleSession } | Failure> {
  try {
    const { data } = await backend<ApiResponse<ConsoleSession>>(
      `services/${serviceId}/panel/console`,
      { method: 'POST' }
    )
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}
