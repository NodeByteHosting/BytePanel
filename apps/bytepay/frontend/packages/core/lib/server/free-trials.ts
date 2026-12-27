import type { FreeTrial } from '@/packages/core/types/api'
import 'server-only'

import { getPanelConfig } from './auth'
import { listFreeTrials } from './client-area'

export async function availableTrials(): Promise<FreeTrial[]> {
  try {
    if (!(await getPanelConfig()).features?.free_trials) return []
    return await listFreeTrials()
  } catch {
    return []
  }
}
