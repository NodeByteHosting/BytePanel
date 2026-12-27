const UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']

/** Human data size (1.2 MB, 350 GB). Binary multiples. Safe on server and client. */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const exponent = Math.min(
    Math.floor(Math.log(bytes) / Math.log(1024)),
    UNITS.length - 1
  )
  const value = bytes / 1024 ** exponent
  return `${value >= 100 ? Math.round(value) : value.toFixed(1)} ${UNITS[exponent]}`
}
