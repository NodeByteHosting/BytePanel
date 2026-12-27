import type { Metadata } from 'next'

import {
  ExtensionNewPage,
  extensionTitle,
} from '../../extensions/_components/extension-pages'

type Props = { searchParams: Promise<{ extension?: string }> }

export async function generateMetadata(): Promise<Metadata> {
  return { title: await extensionTitle('gateway') }
}

export default async function Page({ searchParams }: Props) {
  return (
    <ExtensionNewPage
      type="gateway"
      extension={(await searchParams).extension}
    />
  )
}
