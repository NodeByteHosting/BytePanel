import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { backendRaw } from '@/packages/core/lib/server/backend'

export async function GET() {
  const response = await backendRaw('account/export')

  if (response.status === 401)
    return relativeRedirect(
      `/auth/expired?next=${encodeURIComponent('/account/security')}`
    )
  if (response.status === 429)
    return relativeRedirect('/account/security?export=limited')
  if (!response.ok || !response.body)
    return relativeRedirect('/account/security?export=failed')

  return new Response(response.body, {
    headers: {
      'Content-Type': 'application/zip',
      'Content-Disposition':
        response.headers.get('Content-Disposition') ??
        'attachment; filename="account-data.zip"',
      'Cache-Control': 'private, no-store',
    },
  })
}
