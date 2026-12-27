import type React from 'react'

import { requireUser } from '@/packages/core/lib/server/auth'
import { PanelShell } from '@/packages/ui/components/panel/panel-shell'

export default async function PanelLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const user = await requireUser()

  return <PanelShell user={user}>{children}</PanelShell>
}
