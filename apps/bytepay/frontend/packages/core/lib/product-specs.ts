/**
 * Pulls a short tagline and headline specs out of a product's admin-authored
 * description HTML, for store cards. Products are written like
 *
 *   <p><strong>2 vCores · 4 GB RAM · 50 GB NVMe</strong><br>Great for small communities.</p>
 *   <ul><li><strong>1 vCPU Core</strong>: High-performance compute…</li></ul>
 *
 * so the bold part of each list item (or a "·"-separated bold line) is the spec
 * and the rest is detail. Anything that doesn't fit is simply left out; the
 * full description is on the product page.
 */

export type SpecKind =
  'cpu' | 'memory' | 'storage' | 'network' | 'shield' | 'backup' | 'other'

export interface ProductSpec {
  label: string
  /** Short value for key/value specs ("Storage Limit" → "250 GB"). */
  value: string | null
  /** Longer explanation for feature items. */
  detail: string | null
  kind: SpecKind
}

export interface ProductSummary {
  tagline: string | null
  specs: ProductSpec[]
}

const MAX_SPECS = 8

/** A short phrase after a bold label is its value ("250 GB", "Max 5 keys"); longer text explains it. */
function isShortValue(text: string): boolean {
  return text.length <= 24 || (text.length <= 40 && /\d/.test(text))
}

const ENTITIES: Record<string, string> = {
  amp: '&',
  lt: '<',
  gt: '>',
  quot: '"',
  '#39': "'",
  apos: "'",
  nbsp: ' ',
  middot: '·',
}

function text(html: string): string {
  return html
    .replace(/<br\s*\/?>/gi, ' ')
    .replace(/<[^>]+>/g, '')
    .replace(/&(#\d+|#x[\da-f]+|[a-z]+);/gi, (match, entity: string) => {
      if (entity.startsWith('#x'))
        return String.fromCodePoint(parseInt(entity.slice(2), 16))
      if (entity.startsWith('#') && !(entity in ENTITIES))
        return String.fromCodePoint(Number(entity.slice(1)))
      return ENTITIES[entity.toLowerCase()] ?? match
    })
    .replace(/\s+/g, ' ')
    .trim()
}

export function specKind(label: string): SpecKind {
  const value = label.toLowerCase()
  if (/\b(ram|memory|ddr\d?)\b/.test(value)) return 'memory'
  if (/(cpu|core|thread|ghz)/.test(value)) return 'cpu'
  if (/(ssd|nvme|storage|disk|hdd)/.test(value)) return 'storage'
  if (/(ddos|protect|firewall)/.test(value)) return 'shield'
  if (/backup/.test(value)) return 'backup'
  if (/(bandwidth|network|uplink|port|gbps|mbps|traffic|ipv[46])/.test(value))
    return 'network'
  return 'other'
}

function spec(label: string, rest: string | null): ProductSpec | null {
  const clean = label.replace(/[:：]\s*$/, '').trim()
  if (!clean || clean.length > 80) return null
  const after = rest?.replace(/^[:：\-–—]\s*/, '').trim() || null

  // "Storage Limit: 250 GB" is a key/value pair; "4 GB RAM: lots of memory…" already carries its value
  const labelHasQuantity = /\d/.test(clean)
  if (after && !labelHasQuantity && isShortValue(after)) {
    return {
      label: clean,
      value: after,
      detail: null,
      kind: specKind(`${clean} ${after}`),
    }
  }

  // "Storage Limit: 250 GB of fast, replicated storage…": the leading quantity is the value
  const quantity =
    after && !labelHasQuantity
      ? /^((?:up to |~)?[\d.,]+\s*(?:[a-z%]{1,6}(?:\/[a-z]{1,5})?)?)\b/i.exec(
          after
        )
      : null
  return {
    label: clean,
    value: quantity ? quantity[1].trim() : null,
    detail: after,
    kind: specKind(clean),
  }
}

export function summarizeProduct(
  html: string | null | undefined
): ProductSummary {
  if (!html) return { tagline: null, specs: [] }

  const specs: ProductSpec[] = []

  // List items: <li><strong>Spec</strong>: detail</li>
  for (const [, item] of html.matchAll(/<li[^>]*>([\s\S]*?)<\/li>/gi)) {
    const bold = /<(strong|b)[^>]*>([\s\S]*?)<\/\1>/i.exec(item)
    const found = bold
      ? spec(text(bold[2]), text(item.replace(bold[0], '')))
      : spec(text(item), null)
    if (found) specs.push(found)
  }

  const withoutLists = html.replace(/<(ul|ol)[^>]*>[\s\S]*?<\/\1>/gi, '')
  const paragraphs = [
    ...withoutLists.matchAll(/<p[^>]*>([\s\S]*?)<\/p>/gi),
  ].map((match) => match[1])
  if (paragraphs.length === 0) paragraphs.push(withoutLists)

  let tagline: string | null = null
  for (const paragraph of paragraphs) {
    let rest = paragraph
    const bold = /<(strong|b)[^>]*>([\s\S]*?)<\/\1>/i.exec(paragraph)
    const boldSpecs = bold ? specLine(text(bold[2])) : null
    if (bold && boldSpecs) {
      specs.unshift(...boldSpecs)
      rest = paragraph.replace(bold[0], '')
    }

    for (const line of rest
      .split(/<br\s*\/?>|\r?\n/i)
      .map(text)
      .filter(Boolean)) {
      const lineSpecs = specLine(line)
      if (lineSpecs) specs.unshift(...lineSpecs)
      else if (!tagline) tagline = line
    }
  }

  return { tagline, specs: dedupe(specs).slice(0, MAX_SPECS) }
}

/** "2 vCores / 4 GB RAM / 60 GB SSD" or "a · b · c": specs when every part is a short quantity. */
function specLine(line: string): ProductSpec[] | null {
  const parts = line
    .split(/\s+[\/·|]\s+|\s*·\s*/)
    .map((part) => part.trim())
    .filter(Boolean)
  if (
    parts.length < 2 ||
    !parts.every((part) => /\d/.test(part) && part.length <= 40)
  )
    return null
  return parts
    .map((part) => spec(part, null))
    .filter((part): part is ProductSpec => part !== null)
}

function dedupe(specs: ProductSpec[]): ProductSpec[] {
  const seen = new Set<string>()
  return specs.filter((item) => {
    const key = item.label.toLowerCase()
    if (seen.has(key)) return false
    seen.add(key)
    return true
  })
}
