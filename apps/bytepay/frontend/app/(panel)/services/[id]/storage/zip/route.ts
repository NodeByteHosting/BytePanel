import type { NextRequest } from 'next/server'

import { parseId } from '@/packages/core/lib/server/client-area'
import { backendRaw } from '@/packages/core/lib/server/backend'
import { getRequestContext } from '@/packages/core/lib/server/request-context'

export async function POST(
  request: NextRequest,
  { params }: { params: Promise<{ id: string }> }
) {
  const id = parseId((await params).id)
  const { origin } = await getRequestContext()
  if (!id || !origin || request.headers.get('origin') !== origin)
    return new Response('Not allowed.', { status: 403 })

  const form = await request.formData()
  const response = await backendRaw(`services/${id}/storage/zip`, {
    method: 'POST',
    body: {
      base: String(form.get('base') ?? ''),
      keys: form.getAll('keys').map(String),
      folders: form.getAll('folders').map(String),
    },
    timeoutMs: 600_000,
  })

  if (!response.ok || !response.body) {
    const payload = await response.json().catch(() => null)
    return new Response(payload?.message ?? 'Could not build the zip.', {
      status: response.status === 404 ? 404 : 422,
    })
  }

  return new Response(response.body, {
    headers: {
      'Content-Type': 'application/zip',
      'Content-Disposition':
        response.headers.get('Content-Disposition') ??
        'attachment; filename="download.zip"',
      'Cache-Control': 'private, no-store',
    },
  })
}
