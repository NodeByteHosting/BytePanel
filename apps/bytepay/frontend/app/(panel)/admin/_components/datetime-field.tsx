'use client'

import { useSyncExternalStore } from 'react'

import { Input } from '@/packages/ui/components/ui/input'

const subscribe = () => () => {}

const pad = (value: number) => String(value).padStart(2, '0')

function toLocal(iso: string | null) {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function DateTimeField({
  id,
  value,
  onChange,
  required,
  disabled,
}: {
  id: string
  value: string | null
  onChange: (value: string | null) => void
  required?: boolean
  disabled?: boolean
}) {
  const hydrated = useSyncExternalStore(
    subscribe,
    () => true,
    () => false
  )

  return (
    <Input
      id={id}
      type="datetime-local"
      value={hydrated ? toLocal(value) : ''}
      onChange={(event) =>
        onChange(
          event.target.value ? new Date(event.target.value).toISOString() : null
        )
      }
      className="h-11"
      required={required}
      disabled={disabled || !hydrated}
    />
  )
}
