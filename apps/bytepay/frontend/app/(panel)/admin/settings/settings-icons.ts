import { createElement } from 'react'

import {
  Building2,
  Coins,
  Landmark,
  LifeBuoy,
  LogIn,
  type LucideIcon,
  Mail,
  Receipt,
  Settings2,
  ShieldCheck,
  SlidersHorizontal,
  Timer,
} from 'lucide-react'

const ICONS: Record<string, LucideIcon> = {
  general: Building2,
  security: ShieldCheck,
  'social-login': LogIn,
  tax: Landmark,
  mail: Mail,
  tickets: LifeBuoy,
  cronjob: Timer,
  credits: Coins,
  invoices: Receipt,
  other: SlidersHorizontal,
}

export function SettingsIcon({
  group,
  className,
}: {
  group: string
  className?: string
}) {
  return createElement(ICONS[group] ?? Settings2, { className })
}
