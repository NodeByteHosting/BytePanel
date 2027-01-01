'use server'

import { revalidatePath } from 'next/cache'

import { backend } from '@/packages/core/lib/server/backend'

export async function unlinkDiscordAction(): Promise<{ ok: boolean }> {
  try {
    await backend('account/discord', { method: 'DELETE' })
  } catch {
    return { ok: false }
  }
  revalidatePath('/', 'layout')
  return { ok: true }
}
