import createNextIntlPlugin from 'next-intl/plugin'

const withNextIntl = createNextIntlPlugin('./packages/i18n/request.ts')

const nextConfig = {
  reactCompiler: true,
  output: 'standalone',
  images: {
    unoptimized: true,
  },
  async redirects() {
    return [
      {
        source: '/email/verify/:id/:hash',
        destination: '/verify-email',
        permanent: false,
      },
      { source: '/products', destination: '/store', permanent: false },
      {
        source: '/products/:path*',
        destination: '/store/:path*',
        permanent: false,
      },
      {
        source: '/tickets/create',
        destination: '/tickets/new',
        permanent: false,
      },
      { source: '/knowledgebase', destination: '/help', permanent: true },
      {
        source: '/knowledgebase/category/:slug',
        destination: '/help/category/:slug',
        permanent: true,
      },
      {
        source: '/knowledgebase/article/:slug',
        destination: '/help/articles/:slug',
        permanent: true,
      },
    ]
  },
  async headers() {
    return [
      {
        source: '/(.*)',
        headers: [
          { key: 'X-Content-Type-Options', value: 'nosniff' },
          { key: 'X-Frame-Options', value: 'DENY' },
          { key: 'Referrer-Policy', value: 'strict-origin-when-cross-origin' },
          {
            key: 'Permissions-Policy',
            value:
              'camera=(), microphone=(), geolocation=(), interest-cohort=()',
          },
          {
            key: 'Strict-Transport-Security',
            value: 'max-age=63072000; includeSubDomains; preload',
          },
        ],
      },
    ]
  },
}

export default withNextIntl(nextConfig)
