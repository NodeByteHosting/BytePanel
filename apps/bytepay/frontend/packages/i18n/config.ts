// Shared locale configuration - can be imported by both client and server.
// To add a language: add its code here, its name/flag below, and messages/<code>.json.

export const locales = ['en'] as const

export type Locale = (typeof locales)[number]

export const localeNames: Record<Locale, string> = {
  en: 'English',
}

export const localeFlags: Record<Locale, string> = {
  en: '🇬🇧',
}

export const defaultLocale: Locale = 'en'

// Same cookie name as nodebyte.host, so a language picked on the site carries over
export const LOCALE_COOKIE = 'NEXT_LOCALE'
