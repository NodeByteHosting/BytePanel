import Script from 'next/script'

export function FraudDeviceScript({ enabled }: { enabled?: boolean }) {
  if (!enabled) return null
  return (
    <Script src="https://cdn.fraudlabspro.com/s.js" strategy="lazyOnload" />
  )
}
