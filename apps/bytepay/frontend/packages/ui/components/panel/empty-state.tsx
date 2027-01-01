import type React from 'react'

import type { LucideIcon } from 'lucide-react'

export function EmptyState({ icon: Icon, title, action }: { icon: LucideIcon; title: React.ReactNode; action?: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center gap-4 rounded-xl border border-dashed border-border/80 px-6 py-14 text-center">
      <span className="flex size-12 items-center justify-center rounded-xl bg-primary/10 text-primary">
        <Icon className="size-6" />
      </span>
      <p className="text-muted-foreground">{title}</p>
      {action}
    </div>
  )
}
