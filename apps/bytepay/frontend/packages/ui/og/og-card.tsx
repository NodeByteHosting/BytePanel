import { ImageResponse } from 'next/og'

import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import 'server-only'

export const OG_SIZE = { width: 1200, height: 630 }
export const OG_CONTENT_TYPE = 'image/png'

let logo: Promise<string | null> | null = null

function logoDataUrl() {
  logo ??= readFile(join(process.cwd(), 'public', 'logo.png'))
    .then((file) => `data:image/png;base64,${file.toString('base64')}`)
    .catch(() => null)
  return logo
}

const clip = (value: string | null | undefined, max: number) => {
  const text = (value ?? '').replace(/\s+/g, ' ').trim()
  return text.length > max ? `${text.slice(0, max - 1).trimEnd()}…` : text
}

export const plainText = (html: string | null | undefined) =>
  (html ?? '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&#0?39;|&apos;/g, "'")
    .replace(/&quot;/g, '"')
    .replace(/\s+/g, ' ')
    .trim()

export async function ogCard({
  eyebrow,
  title,
  subtitle,
  chips = [],
  highlight,
}: {
  eyebrow: string
  title: string
  subtitle?: string | null
  chips?: string[]
  highlight?: { label: string; value: string } | null
}) {
  const image = await logoDataUrl()
  const heading = clip(title, 80)

  return new ImageResponse(
    <div
      style={{
        width: '100%',
        height: '100%',
        display: 'flex',
        flexDirection: 'column',
        justifyContent: 'space-between',
        padding: '64px 72px 0',
        backgroundColor: '#050d14',
        backgroundImage:
          'radial-gradient(circle at 0% 0%, rgba(18,164,195,0.28), transparent 45%), radial-gradient(circle at 100% 100%, rgba(11,58,91,0.75), transparent 55%)',
        color: '#f1f6fa',
        fontFamily: 'sans-serif',
      }}
    >
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 18 }}>
          {image ? <img src={image} width={64} height={64} alt="" /> : null}
          <div style={{ display: 'flex', flexDirection: 'column' }}>
            <span
              style={{ fontSize: 34, fontWeight: 700, letterSpacing: -0.5 }}
            >
              NodeByte
            </span>
            <span
              style={{
                fontSize: 15,
                letterSpacing: 4,
                color: '#7fb6c9',
                textTransform: 'uppercase',
              }}
            >
              Hosting
            </span>
          </div>
        </div>
        <div
          style={{
            display: 'flex',
            padding: '10px 22px',
            borderRadius: 999,
            border: '1px solid rgba(18,164,195,0.45)',
            backgroundColor: 'rgba(18,164,195,0.12)',
            color: '#8fdcef',
            fontSize: 22,
            fontWeight: 600,
          }}
        >
          {clip(eyebrow, 40)}
        </div>
      </div>

      <div style={{ display: 'flex', flexDirection: 'column', gap: 22 }}>
        <div
          style={{
            display: 'flex',
            fontSize: heading.length > 40 ? 60 : 76,
            fontWeight: 800,
            lineHeight: 1.08,
            letterSpacing: -1.5,
          }}
        >
          {heading}
        </div>
        {subtitle ? (
          <div
            style={{
              display: 'flex',
              fontSize: 30,
              lineHeight: 1.4,
              color: '#a9c1d1',
              maxWidth: 1000,
            }}
          >
            {clip(subtitle, 150)}
          </div>
        ) : null}
      </div>

      <div style={{ display: 'flex', flexDirection: 'column', gap: 40 }}>
        <div
          style={{
            display: 'flex',
            alignItems: 'flex-end',
            justifyContent: 'space-between',
            gap: 24,
          }}
        >
          <div
            style={{
              display: 'flex',
              flexWrap: 'wrap',
              gap: 12,
              maxWidth: highlight ? 760 : 1056,
            }}
          >
            {chips.slice(0, 5).map((chip) => (
              <div
                key={chip}
                style={{
                  display: 'flex',
                  padding: '10px 18px',
                  borderRadius: 14,
                  backgroundColor: 'rgba(255,255,255,0.06)',
                  border: '1px solid rgba(255,255,255,0.1)',
                  fontSize: 22,
                  color: '#dbe7ef',
                }}
              >
                {clip(chip, 32)}
              </div>
            ))}
          </div>
          {highlight ? (
            <div
              style={{
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'flex-end',
              }}
            >
              <span
                style={{
                  fontSize: 20,
                  color: '#7fb6c9',
                  textTransform: 'uppercase',
                  letterSpacing: 2,
                }}
              >
                {highlight.label}
              </span>
              <span style={{ fontSize: 52, fontWeight: 800, color: '#ffffff' }}>
                {clip(highlight.value, 24)}
              </span>
            </div>
          ) : null}
        </div>
        <div
          style={{
            display: 'flex',
            height: 8,
            margin: '0 -72px',
            backgroundImage:
              'linear-gradient(90deg, #0b3a5b, #12a4c3 60%, #0b3a5b)',
          }}
        />
      </div>
    </div>,
    OG_SIZE
  )
}
