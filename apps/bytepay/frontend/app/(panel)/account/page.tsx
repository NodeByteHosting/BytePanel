import type { Metadata } from 'next'

import { getAccount } from '@/packages/core/lib/server/client-area'
import { getTranslations } from 'next-intl/server'

import { ProfileForm } from './profile-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('account')
  return { title: t('title') }
}

export default async function AccountPage() {
  const account = await getAccount()

  return (
    <ProfileForm
      user={account.data}
      properties={account.meta.custom_properties}
    />
  )
}
