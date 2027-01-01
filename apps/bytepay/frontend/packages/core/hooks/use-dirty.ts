'use client'

import { useCallback, useState } from 'react'

import type { FormState } from '@/packages/core/lib/form-state'

export function useDirty(value: unknown) {
  const snapshot = JSON.stringify(value, (_, entry) =>
    entry instanceof Set ? [...entry].sort() : entry
  )
  const [baseline, setBaseline] = useState(snapshot)
  const [resetting, setResetting] = useState(false)

  if (resetting) {
    setResetting(false)
    setBaseline(snapshot)
  }

  return {
    dirty: !resetting && snapshot !== baseline,
    markSaved: () => setResetting(true),
  }
}

function serializeForm(form: HTMLFormElement) {
  return JSON.stringify(
    [...new FormData(form).entries()]
      .filter(([name]) => !name.startsWith('$ACTION'))
      .map(([name, value]) => [
        name,
        typeof value === 'string' ? value : `${value.name}:${value.size}`,
      ])
  )
}

export function useFormDirty(state?: FormState) {
  const [baseline, setBaseline] = useState<string | null>(null)
  const [current, setCurrent] = useState<string | null>(null)
  const [seen, setSeen] = useState(state)

  if (state !== seen) {
    setSeen(state)
    if (state?.success && current !== null) setBaseline(current)
  }

  const ref = useCallback((form: HTMLFormElement | null) => {
    if (!form) return
    const frame = requestAnimationFrame(() =>
      setBaseline((existing) => existing ?? serializeForm(form))
    )
    const observer = new MutationObserver(() => setCurrent(serializeForm(form)))
    observer.observe(form, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ['value', 'checked', 'name'],
    })
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
    }
  }, [])

  const track = (event: React.FormEvent<HTMLFormElement>) =>
    setCurrent(serializeForm(event.currentTarget))

  return {
    dirty: baseline !== null && current !== null && current !== baseline,
    formProps: { ref, onChange: track, onInput: track },
  }
}
