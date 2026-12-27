'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import type { AdminProductRow } from '@/packages/core/types/admin'
import { Input } from '@/packages/ui/components/ui/input'
import { Switch } from '@/packages/ui/components/ui/switch'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { updateProductAction } from '../actions'

export function ProductControls({
  product,
  canUpdate,
}: {
  product: AdminProductRow
  canUpdate: boolean
}) {
  const t = useTranslations('admin.products')
  const router = useRouter()
  const [pending, startTransition] = useTransition()
  const [stock, setStock] = useState(
    product.stock === null ? '' : String(product.stock)
  )

  const save = (changes: Parameters<typeof updateProductAction>[1]) =>
    startTransition(async () => {
      const result = await updateProductAction(product.id, changes)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(t('updated'))
      router.refresh()
    })

  const saveStock = () => {
    const next = stock.trim() === '' ? null : Number(stock)
    if (
      next === product.stock ||
      (next !== null && (!Number.isInteger(next) || next < 0))
    ) {
      setStock(product.stock === null ? '' : String(product.stock))
      return
    }
    save({ stock: next })
  }

  return (
    <div className="flex items-center justify-end gap-4">
      <Input
        type="number"
        min={0}
        value={stock}
        placeholder={t('unlimited')}
        onChange={(event) => setStock(event.target.value)}
        onBlur={saveStock}
        onKeyDown={(event) =>
          event.key === 'Enter' &&
          (event.currentTarget as HTMLInputElement).blur()
        }
        disabled={!canUpdate || pending}
        aria-label={`${product.name}: ${t('stock')}`}
        className="h-9 w-28"
      />
      <label className="flex items-center gap-2 text-sm text-muted-foreground">
        <Switch
          checked={!product.hidden}
          onCheckedChange={(visible) => save({ hidden: !visible })}
          disabled={!canUpdate || pending}
          aria-label={`${product.name}: ${t('visible')}`}
        />
        {product.hidden ? t('hidden') : t('visible')}
      </label>
    </div>
  )
}
