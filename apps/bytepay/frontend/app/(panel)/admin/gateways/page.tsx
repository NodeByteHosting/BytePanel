import type { Metadata } from 'next'

import {
  ExtensionListPage,
  extensionTitle,
} from '../extensions/_components/extension-pages'

export async function generateMetadata(): Promise<Metadata> {
  return { title: await extensionTitle('gateway') }
}

export default function Page() {
  return <ExtensionListPage type="gateway" />
}
