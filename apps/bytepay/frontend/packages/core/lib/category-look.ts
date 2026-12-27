import {
  Bot,
  Cpu,
  Database,
  Gamepad2,
  type LucideIcon,
  Mic,
  Package,
  Server,
} from 'lucide-react'

export interface CategoryLook {
  icon: LucideIcon
  gradient: string
  color: string
}

const LOOKS: (CategoryLook & { match: RegExp })[] = [
  {
    match: /game|minecraft|rust|hytale|fivem/i,
    icon: Gamepad2,
    gradient: 'from-emerald-500/25 via-primary/10 to-transparent',
    color: 'text-emerald-400',
  },
  {
    match: /dedicated|bare/i,
    icon: Cpu,
    gradient: 'from-orange-500/25 via-red-500/10 to-transparent',
    color: 'text-orange-400',
  },
  {
    match: /vps|virtual|intel|amd|ryzen|xeon|epyc/i,
    icon: Server,
    gradient: 'from-primary/30 via-primary/10 to-transparent',
    color: 'text-primary',
  },
  {
    match: /storage|s3|object/i,
    icon: Database,
    gradient: 'from-sky-500/25 via-cyan-500/10 to-transparent',
    color: 'text-sky-400',
  },
  {
    match: /bot|discord/i,
    icon: Bot,
    gradient: 'from-indigo-500/25 via-violet-500/10 to-transparent',
    color: 'text-indigo-400',
  },
  {
    match: /voice|lavalink|teamspeak|audio/i,
    icon: Mic,
    gradient: 'from-pink-500/25 via-rose-500/10 to-transparent',
    color: 'text-pink-400',
  },
]

const FALLBACK: CategoryLook = {
  icon: Package,
  gradient: 'from-accent/25 via-primary/10 to-transparent',
  color: 'text-accent',
}

/** Icon and colours for a store category, matched on its slug and name. */
export function categoryLook(
  ...names: (string | null | undefined)[]
): CategoryLook {
  const text = names.filter(Boolean).join(' ')
  return LOOKS.find((look) => look.match.test(text)) ?? FALLBACK
}
