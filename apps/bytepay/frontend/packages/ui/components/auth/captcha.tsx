'use client'

import { useEffect, useId, useRef, useState } from 'react'

import { useTheme } from 'next-themes'

import type { CaptchaProvider } from '@/packages/core/types/api'

interface CaptchaProps {
  provider: CaptchaProvider
  siteKey: string
  name?: string
}

interface Widget {
  render: (el: HTMLElement, options: Record<string, unknown>) => string | number
  reset?: (id?: string | number) => void
  remove?: (id: string | number) => void
  ready?: (cb: () => void) => void
  execute?: (siteKey: string, options: { action: string }) => Promise<string>
}

const SCRIPTS: Record<CaptchaProvider, { src: string; global: string }> = {
  turnstile: { src: 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit', global: 'turnstile' },
  hcaptcha: { src: 'https://js.hcaptcha.com/1/api.js?render=explicit', global: 'hcaptcha' },
  'recaptcha-v2': { src: 'https://www.google.com/recaptcha/api.js?render=explicit', global: 'grecaptcha' },
  'recaptcha-v3': { src: 'https://www.google.com/recaptcha/api.js?render=', global: 'grecaptcha' },
}

const loading = new Map<string, Promise<Widget>>()

function loadProvider(provider: CaptchaProvider, siteKey: string): Promise<Widget> {
  const { src, global } = SCRIPTS[provider]
  const url = provider === 'recaptcha-v3' ? src + encodeURIComponent(siteKey) : src

  if (!loading.has(url)) {
    loading.set(
      url,
      new Promise((resolve, reject) => {
        const script = document.createElement('script')
        script.src = url
        script.async = true
        script.defer = true
        script.onerror = () => reject(new Error(`Failed to load ${provider}`))
        script.onload = () => {
          const poll = () => {
            const widget = (window as unknown as Record<string, Widget | undefined>)[global]
            if (widget?.render || widget?.execute) {
              if (widget.ready) widget.ready(() => resolve(widget))
              else resolve(widget)
            } else setTimeout(poll, 50)
          }
          poll()
        }
        document.head.appendChild(script)
      })
    )
  }
  return loading.get(url)!
}

export function Captcha({ provider, siteKey, name = 'captcha' }: CaptchaProps) {
  const container = useRef<HTMLDivElement>(null)
  const [token, setToken] = useState('')
  const { resolvedTheme } = useTheme()
  const id = useId()

  useEffect(() => {
    let cancelled = false
    let widgetId: string | number | undefined
    let widget: Widget | undefined
    let refresh: ReturnType<typeof setInterval> | undefined

    loadProvider(provider, siteKey)
      .then((loaded) => {
        if (cancelled || !container.current) return
        widget = loaded

        if (provider === 'recaptcha-v3') {
          const fetchToken = () => loaded.execute!(siteKey, { action: 'submit' }).then((t) => !cancelled && setToken(t))
          fetchToken()
          refresh = setInterval(fetchToken, 90_000)
          return
        }

        widgetId = loaded.render(container.current, {
          sitekey: siteKey,
          theme: resolvedTheme === 'light' ? 'light' : 'dark',
          callback: (value: string) => setToken(value),
          'expired-callback': () => setToken(''),
          'error-callback': () => setToken(''),
        })
      })
      .catch((error) => console.error(error))

    return () => {
      cancelled = true
      if (refresh) clearInterval(refresh)
      if (widget && widgetId !== undefined) {
        if (widget.remove) widget.remove(widgetId)
        else widget.reset?.(widgetId)
      }
    }
  }, [provider, siteKey, resolvedTheme])

  return (
    <div className="flex justify-center">
      <div ref={container} id={id} />
      <input type="hidden" name={name} value={token} />
    </div>
  )
}
