import Link from 'next/link'

import { categoryLook } from '@/packages/core/lib/category-look'
import type { StoreCategory } from '@/packages/core/types/api'
import { ArrowRight } from 'lucide-react'

import { cn } from '@/lib/utils'

function plainText(html: string | null): string | null {
  if (!html) return null
  const text = html
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ')
    .trim()
  return text || null
}

export function CategoryCard({
  category,
  cta,
}: {
  category: StoreCategory
  cta: string
}) {
  const {
    icon: Icon,
    gradient,
    color,
  } = categoryLook(category.slug, category.name)
  const description = plainText(category.description)

  return (
    <Link
      href={`/store/${category.slug}`}
      className="group relative flex flex-col overflow-hidden rounded-2xl border border-border/50 bg-card/30 backdrop-blur-sm transition-all duration-300 hover:-translate-y-0.5 hover:border-primary/40 hover:shadow-2xl hover:shadow-primary/10"
    >
      {category.image_url ? (
        <img
          src={category.image_url}
          alt=""
          className="h-40 w-full object-cover"
        />
      ) : (
        <div
          className={cn(
            'relative flex h-40 items-center justify-center overflow-hidden bg-linear-to-br',
            gradient
          )}
        >
          <Icon className={cn('absolute size-52 opacity-[0.07]', color)} />
          <div className="relative flex size-16 items-center justify-center rounded-2xl border border-white/10 bg-background/10 backdrop-blur-sm transition-transform duration-300 group-hover:scale-105">
            <Icon className={cn('size-8', color)} />
          </div>
        </div>
      )}
      <div className="flex flex-1 flex-col p-6">
        <h3 className="text-xl font-bold">{category.name}</h3>
        {description && (
          <p className="mt-2 line-clamp-3 text-sm leading-relaxed text-muted-foreground">
            {description}
          </p>
        )}
        <span className="mt-auto inline-flex items-center gap-2 pt-5 text-sm font-medium text-primary">
          {cta}
          <ArrowRight className="size-4 transition-transform group-hover:translate-x-0.5" />
        </span>
      </div>
    </Link>
  )
}
