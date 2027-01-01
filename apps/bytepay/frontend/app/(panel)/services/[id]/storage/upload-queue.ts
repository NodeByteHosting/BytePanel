'use client'

import { useCallback, useRef, useState } from 'react'

import { storageAction } from './actions'

export type UploadStatus =
  'queued' | 'uploading' | 'done' | 'failed' | 'cancelled'

export interface UploadItem {
  id: number
  key: string
  file: File
  size: number
  loaded: number
  status: UploadStatus
  error?: string
}

const MAX_PARALLEL = 3

function putPart(
  url: string,
  chunk: Blob,
  onProgress: (loaded: number) => void,
  signal: AbortSignal
): Promise<string> {
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest()
    request.open('PUT', url)
    request.setRequestHeader('Content-Type', 'application/octet-stream')
    request.upload.onprogress = (event) => onProgress(event.loaded)
    request.onload = () => {
      let data: { etag?: string; message?: string } = {}
      try {
        data = JSON.parse(request.responseText)
      } catch {}
      if (request.status >= 200 && request.status < 300 && data.etag)
        resolve(data.etag)
      else
        reject(new Error(data.message || `Upload failed (${request.status})`))
    }
    request.onerror = () => reject(new Error('Network error'))
    request.onabort = () => reject(new DOMException('Cancelled', 'AbortError'))
    signal.addEventListener('abort', () => request.abort(), { once: true })
    request.send(chunk)
  })
}

export function useUploadQueue({
  serviceId,
  partSize,
  onFinished,
}: {
  serviceId: number
  partSize: number
  onFinished: () => void
}) {
  const [uploads, setUploads] = useState<UploadItem[]>([])
  const pending = useRef<UploadItem[]>([])
  const controllers = useRef(new Map<number, AbortController>())
  const running = useRef(0)
  const sequence = useRef(0)

  const patch = useCallback((id: number, change: Partial<UploadItem>) => {
    setUploads((current) =>
      current.map((item) => (item.id === id ? { ...item, ...change } : item))
    )
  }, [])

  const run = useCallback(
    async (item: UploadItem) => {
      const controller = new AbortController()
      controllers.current.set(item.id, controller)
      patch(item.id, { status: 'uploading' })

      let uploadId: string | null = null
      try {
        const started = await storageAction<{ uploadId: string }>(
          serviceId,
          'uploadStart',
          {
            key: item.key,
            contentType: item.file.type || 'application/octet-stream',
            size: item.size,
          }
        )
        if (!started.ok) throw new Error(started.error)
        uploadId = started.data.uploadId

        const parts: Record<number, string> = {}
        const count = Math.max(1, Math.ceil(item.size / partSize))
        for (let part = 1; part <= count; part++) {
          const offset = (part - 1) * partSize
          const query = new URLSearchParams({
            key: item.key,
            uploadId,
            part: String(part),
          })
          parts[part] = await putPart(
            `/services/${serviceId}/storage/part?${query}`,
            item.file.slice(offset, offset + partSize),
            (loaded) => patch(item.id, { loaded: offset + loaded }),
            controller.signal
          )
        }

        const completed = await storageAction(serviceId, 'uploadComplete', {
          key: item.key,
          uploadId,
          parts,
        })
        if (!completed.ok) throw new Error(completed.error)
        patch(item.id, { status: 'done', loaded: item.size })
      } catch (error) {
        const cancelled = controller.signal.aborted
        if (uploadId)
          void storageAction(serviceId, 'uploadAbort', {
            key: item.key,
            uploadId,
          })
        patch(item.id, {
          status: cancelled ? 'cancelled' : 'failed',
          error: cancelled ? undefined : (error as Error).message,
        })
      } finally {
        controllers.current.delete(item.id)
      }
    },
    [partSize, patch, serviceId]
  )

  const pump = useCallback(() => {
    const start = () => {
      while (running.current < MAX_PARALLEL && pending.current.length) {
        const next = pending.current.shift()!
        running.current++
        void run(next).finally(() => {
          running.current--
          if (!pending.current.length && running.current === 0) onFinished()
          start()
        })
      }
    }
    start()
  }, [onFinished, run])

  const enqueue = useCallback(
    (files: { file: File; key: string }[]) => {
      const items = files.map(({ file, key }) => ({
        id: ++sequence.current,
        key,
        file,
        size: file.size,
        loaded: 0,
        status: 'queued' as const,
      }))
      setUploads((current) => [...current, ...items])
      pending.current.push(...items)
      pump()
    },
    [pump]
  )

  const cancel = useCallback(
    (id: number) => {
      const queued = pending.current.findIndex((item) => item.id === id)
      if (queued >= 0) {
        pending.current.splice(queued, 1)
        patch(id, { status: 'cancelled' })
      }
      controllers.current.get(id)?.abort()
    },
    [patch]
  )

  const clearFinished = useCallback(
    () =>
      setUploads((current) =>
        current.filter(
          (item) => item.status === 'queued' || item.status === 'uploading'
        )
      ),
    []
  )

  return { uploads, enqueue, cancel, clearFinished }
}
