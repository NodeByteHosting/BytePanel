import type { NextRequest } from 'next/server'

import { parseId } from '@/packages/core/lib/server/client-area'
import { backendRaw } from '@/packages/core/lib/server/backend'
import { getRequestContext } from '@/packages/core/lib/server/request-context'

export async function PUT(
  request: NextRequest,
  { params }: { params: Promise<{ id: string }> }
) {
  const id = parseId((await params).id)
  const { origin } = await getRequestContext()
  if (!id || !origin || request.headers.get('origin') !== origin)
    return Response.json({ message: 'Not allowed.' }, { status: 403 })
  if (!request.body)
    return Response.json({ message: 'Empty upload.' }, { status: 422 })

  const query = request.nextUrl.searchParams
  const response = await backendRaw(`services/${id}/storage/uploads/part`, {
    method: 'PUT',
    raw: request.body,
    query: {
      key: query.get('key'),
      uploadId: query.get('uploadId'),
      part: query.get('part'),
    },
    timeoutMs: 120_000,
  })

  return new Response(response.body, {
    status: response.status,
    headers: { 'Content-Type': 'application/json' },
  })
}
