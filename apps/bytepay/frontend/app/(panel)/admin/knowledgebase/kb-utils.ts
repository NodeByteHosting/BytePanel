import type { AdminKbCategory } from '@/packages/core/types/admin'

export const slugify = (value: string) =>
  value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')

export function categoryTree(categories: AdminKbCategory[]) {
  const ids = new Set(categories.map((category) => category.id))
  const rows: { category: AdminKbCategory; depth: number }[] = []
  const visit = (parentId: number | null, depth: number) => {
    for (const category of categories.filter((entry) =>
      parentId === null
        ? !entry.parent_id || !ids.has(entry.parent_id)
        : entry.parent_id === parentId
    )) {
      rows.push({ category, depth })
      visit(category.id, depth + 1)
    }
  }
  visit(null, 0)
  return rows
}

export function categoryOptions(categories: AdminKbCategory[]) {
  return categoryTree(categories).map(({ category, depth }) => ({
    category,
    label: `${'— '.repeat(depth)}${category.name}`,
  }))
}

export function descendants(categories: AdminKbCategory[], id: number) {
  const found = new Set<number>([id])
  let grew = true
  while (grew) {
    grew = false
    for (const category of categories) {
      if (
        category.parent_id &&
        found.has(category.parent_id) &&
        !found.has(category.id)
      ) {
        found.add(category.id)
        grew = true
      }
    }
  }
  return found
}
