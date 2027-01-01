import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import { Search } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

interface SearchBarProps {
  path: string
  value: string | undefined
  /** Other filters to keep when searching. */
  keep?: Record<string, string | undefined>
  placeholder?: string
  children?: React.ReactNode
}

/** Plain GET form, so search works without JavaScript and results are linkable. */
export async function SearchBar({
  path,
  value,
  keep = {},
  placeholder,
  children,
}: SearchBarProps) {
  const t = await getTranslations('admin.common')

  return (
    <form
      action={path}
      method="get"
      className="flex flex-wrap items-center gap-2"
    >
      {Object.entries(keep).map(([name, keptValue]) =>
        keptValue ? (
          <input key={name} type="hidden" name={name} value={keptValue} />
        ) : null
      )}
      <div className="relative min-w-0 flex-1 basis-64">
        <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          type="search"
          name="search"
          defaultValue={value}
          placeholder={placeholder ?? t('searchPlaceholder')}
          aria-label={t('search')}
          className="h-10 pl-9"
        />
      </div>
      {children}
      <Button type="submit" variant="outline" className="h-10 rounded-full">
        {t('search')}
      </Button>
    </form>
  )
}
