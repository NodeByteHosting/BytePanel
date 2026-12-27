import type { NextRequest } from 'next/server'

import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { parseId } from '@/packages/core/lib/server/client-area'
import { backendRaw } from '@/packages/core/lib/server/backend'

export async function GET(
  _: NextRequest,
  { params }: { params: Promise<{ id: string }> }
) {
  const id = parseId((await params).id)
  if (!id) return new Response('Not found', { status: 404 })

  const response = await backendRaw(`invoices/${id}/pdf`)

  if (response.status === 401)
    return relativeRedirect(
      `/auth/expired?next=${encodeURIComponent(`/invoices/${id}`)}`
    )
  if (!response.ok || !response.body)
    return new Response('Not found', {
      status: response.status === 404 ? 404 : 502,
    })

  return new Response(response.body, {
    headers: {
      'Content-Type': 'application/pdf',
      'Content-Disposition':
        response.headers.get('Content-Disposition') ??
        `attachment; filename="invoice-${id}.pdf"`,
      'Cache-Control': 'private, no-store',
    },
  })
}
