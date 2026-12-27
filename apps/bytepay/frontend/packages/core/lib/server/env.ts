import 'server-only'

function required(name: string, legacy?: string): string {
  const value = process.env[name] || (legacy && process.env[legacy])
  if (!value) {
    throw new Error(
      `Missing required environment variable ${name}. See .env.example.`
    )
  }
  return value
}

export const env = {
  get backendUrl() {
    return required('BACKEND_URL', 'PAYMENTER_URL').replace(/\/+$/, '')
  },
  get panelKey() {
    return required('BACKEND_PANEL_KEY', 'PAYMENTER_PANEL_KEY')
  },
  get allowedHosts(): string[] {
    return (process.env.ALLOWED_HOSTS ?? '')
      .split(',')
      .map((host) => host.trim().toLowerCase())
      .filter(Boolean)
  },
  get trustProxy() {
    return process.env.TRUST_PROXY === 'true'
  },
  get isProduction() {
    return process.env.NODE_ENV === 'production'
  },
}
