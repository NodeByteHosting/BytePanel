import type React from 'react'

import type { Metadata } from 'next'
import { Geist, Geist_Mono } from 'next/font/google'
import { cookies } from 'next/headers'

import { ALL_THEME_ENTRIES } from '@/packages/core/constants/themes'
import { LocaleProvider } from '@/packages/core/hooks/use-locale'
import { getRequestContext } from '@/packages/core/lib/server/request-context'
import type { Locale } from '@/packages/i18n/config'
import { ThemeProvider } from '@/packages/ui/components/theme-provider'
import { Toaster } from '@/packages/ui/components/ui/sonner'
import { NextIntlClientProvider } from 'next-intl'
import { getLocale, getTranslations } from 'next-intl/server'

import './globals.css'

const geist = Geist({ subsets: ['latin'], variable: '--font-geist-sans' })
const geistMono = Geist_Mono({
  subsets: ['latin'],
  variable: '--font-geist-mono',
})

export async function generateMetadata(): Promise<Metadata> {
  const [t, context] = await Promise.all([
    getTranslations('meta'),
    getRequestContext(),
  ])
  return {
    metadataBase: context.origin ? new URL(context.origin) : undefined,
    title: { default: t('title'), template: `%s | ${t('title')}` },
    openGraph: { siteName: t('title'), type: 'website', locale: 'en_GB' },
    twitter: { card: 'summary_large_image' },
    description: t('description'),
    applicationName: t('title'),
    icons: { icon: '/favicon.ico', shortcut: '/logo.png', apple: '/logo.png' },
    // Account pages are private; nothing here should be indexed
    robots: { index: false, follow: false },
  }
}

export default async function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  // Same theme cookie as nodebyte.host, so SSR renders the right theme class with no flash
  const themeCookie = (await cookies()).get('theme')?.value
  const knownThemes = [
    'light',
    'dark',
    ...ALL_THEME_ENTRIES.map((entry) => entry.value),
  ]
  const themeClass =
    themeCookie && knownThemes.includes(themeCookie) ? themeCookie : undefined

  const locale = await getLocale()

  return (
    <html
      lang={locale}
      className={[geist.variable, geistMono.variable, themeClass]
        .filter(Boolean)
        .join(' ')}
      translate="no"
      suppressHydrationWarning
    >
      <head>
        <meta name="google" content="notranslate" />
      </head>
      <body className="font-sans antialiased notranslate">
        <NextIntlClientProvider>
          <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
            <LocaleProvider initialLocale={locale as Locale}>
              {children}
            </LocaleProvider>
          </ThemeProvider>
        </NextIntlClientProvider>
        <Toaster />
      </body>
    </html>
  )
}
