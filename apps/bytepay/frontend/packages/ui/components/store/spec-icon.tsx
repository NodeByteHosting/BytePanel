import type { SpecKind } from '@/packages/core/lib/product-specs'
import {
  Archive,
  Check,
  Cpu,
  HardDrive,
  type LucideIcon,
  MemoryStick,
  Network,
  Shield,
} from 'lucide-react'

const ICONS: Record<SpecKind, LucideIcon> = {
  cpu: Cpu,
  memory: MemoryStick,
  storage: HardDrive,
  network: Network,
  shield: Shield,
  backup: Archive,
  other: Check,
}

export function SpecIcon({
  kind,
  className,
}: {
  kind: SpecKind
  className?: string
}) {
  const Icon = ICONS[kind]
  return <Icon className={className} aria-hidden />
}
