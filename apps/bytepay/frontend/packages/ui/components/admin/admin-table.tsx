import type React from 'react'

import Link from 'next/link'

import { cn } from '@/lib/utils'

/** Dense, horizontally scrollable table for admin lists. */
export function AdminTable({
  head,
  children,
}: {
  head: React.ReactNode[]
  children: React.ReactNode
}) {
  return (
    <div className="overflow-hidden rounded-xl border border-border/60 bg-card/60">
      <div className="relative overflow-x-auto">
        <table className="w-full min-w-[720px] text-sm">
          <thead>
            <tr className="border-b border-border/60 text-left text-xs font-medium uppercase tracking-wide text-muted-foreground">
              {head.map((cell, index) => (
                <th
                  key={index}
                  className="whitespace-nowrap px-4 py-3 font-medium"
                >
                  {cell}
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y divide-border/40">{children}</tbody>
        </table>
      </div>
    </div>
  )
}

/** A row that links to its detail page (the first cell holds the real link for keyboard users). */
export function AdminRow({
  children,
  className,
}: {
  children: React.ReactNode
  className?: string
}) {
  return (
    <tr className={cn('transition-colors hover:bg-muted/30', className)}>
      {children}
    </tr>
  )
}

export function Cell({
  children,
  className,
}: {
  children?: React.ReactNode
  className?: string
}) {
  return <td className={cn('px-4 py-3 align-middle', className)}>{children}</td>
}

export function CellLink({
  href,
  children,
  sub,
}: {
  href: string
  children: React.ReactNode
  sub?: React.ReactNode
}) {
  return (
    <td className="px-4 py-3 align-middle">
      <Link
        href={href}
        className="font-medium hover:text-primary hover:underline"
      >
        {children}
      </Link>
      {sub && <div className="text-xs text-muted-foreground">{sub}</div>}
    </td>
  )
}

export function EmptyRow({
  colSpan,
  children,
}: {
  colSpan: number
  children: React.ReactNode
}) {
  return (
    <tr>
      <td
        colSpan={colSpan}
        className="px-4 py-12 text-center text-muted-foreground"
      >
        {children}
      </td>
    </tr>
  )
}
