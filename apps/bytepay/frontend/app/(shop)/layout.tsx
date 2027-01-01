import type React from 'react'

import { getCurrentUser } from '@/packages/core/lib/server/auth'
import { PanelShell } from '@/packages/ui/components/panel/panel-shell'

/** Store and cart: open to guests, with the full panel chrome when signed in. */
export default async function ShopLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const user = await getCurrentUser()

  return <PanelShell user={user}>{children}</PanelShell>
}
