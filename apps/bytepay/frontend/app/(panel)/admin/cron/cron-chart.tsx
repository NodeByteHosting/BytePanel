'use client'

import type { AdminCronStats } from '@/packages/core/types/admin'
import {
  type ChartConfig,
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  ChartTooltipContent,
} from '@/packages/ui/components/ui/chart'
import { useFormatter, useTranslations } from 'next-intl'
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from 'recharts'

import { CRON_KEYS } from './keys'

export function CronChart({ series }: { series: AdminCronStats['series'] }) {
  const t = useTranslations('admin.cron.keys')
  const format = useFormatter()

  const config = Object.fromEntries(
    CRON_KEYS.map((key, index) => [
      key,
      { label: t(key), color: `var(--chart-${index + 1})` },
    ])
  ) satisfies ChartConfig

  const day = (value: string) =>
    format.dateTime(new Date(`${value}T00:00:00`), {
      month: 'short',
      day: 'numeric',
    })

  return (
    <ChartContainer config={config} className="aspect-auto h-72 w-full">
      <BarChart data={series} margin={{ left: -16, right: 8 }}>
        <CartesianGrid vertical={false} />
        <XAxis
          dataKey="date"
          tickLine={false}
          axisLine={false}
          tickMargin={8}
          minTickGap={24}
          tickFormatter={day}
        />
        <YAxis allowDecimals={false} tickLine={false} axisLine={false} />
        <ChartTooltip
          content={
            <ChartTooltipContent
              labelFormatter={(value) => day(String(value))}
            />
          }
        />
        <ChartLegend content={<ChartLegendContent />} />
        {CRON_KEYS.map((key) => (
          <Bar
            key={key}
            dataKey={key}
            stackId="cron"
            fill={`var(--color-${key})`}
          />
        ))}
      </BarChart>
    </ChartContainer>
  )
}
