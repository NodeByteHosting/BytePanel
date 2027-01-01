/**
 * Resolve a CSS custom property (e.g. "--primary", stored as oklch) to a hex colour,
 * for third-party widgets like Stripe Elements that only accept hex/rgb. Uses a
 * 1×1 canvas so any colour syntax the browser understands works. Browser-only.
 */
export function cssVarToHex(name: string, fallback: string): string {
  try {
    const value = getComputedStyle(document.documentElement)
      .getPropertyValue(name)
      .trim()
    if (!value) return fallback

    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 1
    const context = canvas.getContext('2d', { willReadFrequently: true })
    if (!context) return fallback

    context.fillStyle = value
    context.fillRect(0, 0, 1, 1)
    const [r, g, b] = context.getImageData(0, 0, 1, 1).data
    return `#${[r, g, b].map((channel) => channel.toString(16).padStart(2, '0')).join('')}`
  } catch {
    return fallback
  }
}

/** Relative luminance (0 = black, 1 = white) of a #rrggbb colour. */
export function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map(
    (i) => parseInt(hex.slice(i, i + 2), 16) / 255
  )
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
