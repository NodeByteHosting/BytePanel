import type { Metadata } from 'next'

import {
  ExtensionDetailPage,
  extensionTitle,
} from '../../extensions/_components/extension-pages'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata(): Promise<Metadata> {
  return { title: await extensionTitle('gateway') }
}

export default async function Page({ params }: Props) {
  return <ExtensionDetailPage type="gateway" id={(await params).id} />
}
