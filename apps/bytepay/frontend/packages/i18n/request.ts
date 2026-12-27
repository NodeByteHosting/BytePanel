import { cookies } from 'next/headers'
import { getRequestConfig } from 'next-intl/server'

import { defaultLocale, LOCALE_COOKIE, locales, type Locale } from './config'

export default getRequestConfig(async () => {
  const cookieStore = await cookies()
  const localeCookie = cookieStore.get(LOCALE_COOKIE)?.value
  const locale = locales.includes(localeCookie as Locale) ? (localeCookie as Locale) : defaultLocale

  const fallback = (await import('../../messages/en.json')).default
  const messages =
    locale === defaultLocale ? fallback : deepMerge(fallback, (await import(`../../messages/${locale}.json`)).default)

  return { locale, messages, timeZone: 'UTC', now: new Date() }
})

type Messages = { [key: string]: string | Messages }

function deepMerge(base: Messages, override: Messages): Messages {
  const result: Messages = { ...base }
  for (const [key, value] of Object.entries(override)) {
    const current = result[key]
    result[key] =
      typeof value === 'object' && typeof current === 'object' ? deepMerge(current, value) : value
  }
  return result
}
