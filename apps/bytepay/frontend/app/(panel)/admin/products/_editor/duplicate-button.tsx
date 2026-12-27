'use client'

import { useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Copy } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { duplicateProductAction } from '../../config-actions'

export function DuplicateProductButton({ id }: { id: number }) {
  const t = useTranslations('admin.productEditor')
  const router = useRouter()
  const [pending, start] = useTransition()

  return (
    <Button
      variant="outline"
      className="rounded-full"
      disabled={pending}
      onClick={() =>
        start(async () => {
          const result = await duplicateProductAction(id)
          if (!result.ok) return void toast.error(result.error)
          toast.success(t('duplicated'))
          router.push(`/admin/products/${result.data.id}`)
        })
      }
    >
      {pending ? <Spinner /> : <Copy className="size-4" />}
      {t('duplicate')}
    </Button>
  )
}
