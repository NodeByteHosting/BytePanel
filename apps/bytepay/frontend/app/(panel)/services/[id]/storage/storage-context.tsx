'use client'

import { createContext, useContext } from 'react'

import type {
  StorageCapabilities,
  StorageOverview,
} from '@/packages/core/types/api'

import {
  type StorageOperation,
  type StorageResult,
  storageAction,
} from './actions'

export interface StorageContextValue {
  serviceId: number
  overview: StorageOverview
  capabilities: StorageCapabilities
  setOverview: (update: (current: StorageOverview) => StorageOverview) => void
  call: <T>(
    operation: StorageOperation,
    payload?: Record<string, unknown>
  ) => Promise<StorageResult<T>>
}

export const StorageContext = createContext<StorageContextValue | null>(null)

export function useStorage() {
  const value = useContext(StorageContext)
  if (!value) throw new Error('useStorage must be used inside StorageManager')
  return value
}

export function bindStorage(serviceId: number) {
  return <T,>(operation: StorageOperation, payload?: Record<string, unknown>) =>
    storageAction<T>(serviceId, operation, payload)
}

export function formatBytes(bytes: number | null | undefined) {
  const value = Number(bytes) || 0
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit++
  }
  return `${unit === 0 ? size : size.toFixed(size >= 100 ? 0 : 1)} ${units[unit]}`
}

export function joinKey(prefix: string, name: string) {
  return `${prefix}${name}`.replace(/\/{2,}/g, '/')
}
