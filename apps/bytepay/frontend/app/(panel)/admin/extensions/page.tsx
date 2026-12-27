import type { Metadata } from 'next'

import {
  ExtensionListPage,
  extensionTitle,
} from '../extensions/_components/extension-pages'

export async function generateMetadata(): Promise<Metadata> {
  return { title: await extensionTitle('other') }
}

export default function Page() {
  return <ExtensionListPage type="other" />
}
