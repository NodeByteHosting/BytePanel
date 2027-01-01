import type { NextRequest } from 'next/server'

import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { parseId } from '@/packages/core/lib/server/client-area'
import { backendRaw } from '@/packages/core/lib/server/backend'

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export async function GET(
  _: NextRequest,
  { params }: { params: Promise<{ id: string; attachment: string }> }
) {
  const { id: rawId, attachment } = await params
  const id = parseId(rawId)
  if (!id || !UUID.test(attachment))
    return new Response('Not found', { status: 404 })

  const response = await backendRaw(
    `admin/tickets/${id}/attachments/${attachment}`
  )

  if (response.status === 401)
    return relativeRedirect(
      `/auth/expired?next=${encodeURIComponent(`/admin/tickets/${id}`)}`
    )
  if (!response.ok || !response.body)
    return new Response('Not found', {
      status: response.status === 404 ? 404 : 502,
    })

  return new Response(response.body, {
    headers: {
      'Content-Type': 'application/octet-stream',
      'Content-Disposition':
        response.headers.get('Content-Disposition') ?? 'attachment',
      'X-Content-Type-Options': 'nosniff',
      'Cache-Control': 'private, no-store',
    },
  })
}
