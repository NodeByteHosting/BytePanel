import type React from 'react'

import type { Metadata } from 'next'

import { requireAdmin } from '@/packages/core/lib/server/admin'

export const metadata: Metadata = {
  title: { template: '%s · Admin', default: 'Admin' },
}

export default async function AdminLayout({
  children,
}: {
  children: React.ReactNode
}) {
  await requireAdmin()

  return <div className="mx-auto max-w-7xl space-y-6">{children}</div>
}
