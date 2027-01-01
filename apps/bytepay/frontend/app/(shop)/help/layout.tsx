import { redirect } from 'next/navigation'

import { HELP_CENTER_URL } from '@/packages/core/constants/links'
import { getPanelConfig } from '@/packages/core/lib/server/auth'

export default async function HelpLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const config = await getPanelConfig().catch(() => null)
  if (config && !config.features?.knowledgebase) redirect(HELP_CENTER_URL)

  return children
}
