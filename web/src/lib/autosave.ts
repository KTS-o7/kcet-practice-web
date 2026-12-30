import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, ApiError, isTransient } from './api'

export type SaveStatus = 'idle' | 'saving' | 'saved' | 'retrying'
export type Payload = { choices: number[]; text?: string; marked: boolean; time_ms: number }

export interface AutosaveHandlers {
  /** The server says the attempt is closed: nothing more can be saved. */
  onClosed: () => void
  /** A save was refused (answer limit, closed section, bad request). `payload` is what was refused. */
  onRejected?: (qid: string, message: string, payload: Payload) => void
  /** A save reached the server; `payload` is what it stored. */
  onSaved?: (qid: string, payload: Payload) => void
}

/**
 * Per-question autosave. Payloads are built at send time, so a retry always carries the latest state.
 * Batches run one at a time, so two PUTs for the same question never race. Everything that decides
 * when to send lives in refs, so a rerender never restarts or delays a save.
 */
export function useAutosave(attemptId: string, build: (qid: string) => Payload, handlers: AutosaveHandlers) {
  const pending = useRef(new Set<string>())
  const inflight = useRef<Promise<void> | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const delay = useRef(2000)
  const stopped = useRef(false)
  const buildRef = useRef(build)
  const handlersRef = useRef(handlers)
  buildRef.current = build
  handlersRef.current = handlers
  const [status, setStatus] = useState<SaveStatus>('idle')

  const runRef = useRef<() => Promise<void>>(async () => {})

  const schedule = useCallback((ms: number) => {
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => void runRef.current(), ms)
  }, [])

  runRef.current = async () => {
    if (stopped.current) return
    if (inflight.current) {
      await inflight.current
      if (pending.current.size) return runRef.current()
      return
    }
    if (!pending.current.size) return
    window.clearTimeout(timer.current)
    const batch = [...pending.current].map((qid) => ({ qid, body: buildRef.current(qid) }))
    pending.current.clear()
    setStatus('saving')
    const job = (async () => {
      const results = await Promise.allSettled(batch.map(({ qid, body }) => api.saveResponse(attemptId, qid, body)))
      let failed = false
      results.forEach((r, i) => {
        const { qid, body } = batch[i]
        if (r.status === 'fulfilled') {
          handlersRef.current.onSaved?.(qid, body)
          return
        }
        const err = r.reason
        if (err instanceof ApiError && err.status === 409) {
          handlersRef.current.onClosed()
          return
        }
        if (isTransient(err)) {
          pending.current.add(qid)
          failed = true
          return
        }
        // 400/404/422: retrying cannot help. The caller decides what to show and what to undo.
        handlersRef.current.onRejected?.(qid, err instanceof Error ? err.message : 'That answer could not be saved.', body)
      })
      if (failed) {
        setStatus('retrying')
        schedule(delay.current)
        delay.current = Math.min(delay.current * 2, 20_000)
      } else {
        delay.current = 2000
        if (pending.current.size) schedule(300)
        else setStatus('saved')
      }
    })()
    inflight.current = job
    try {
      await job
    } finally {
      inflight.current = null
    }
  }

  const queue = useCallback(
    (qid: string, ms = 450) => {
      if (stopped.current) return
      pending.current.add(qid)
      schedule(ms)
    },
    [schedule],
  )

  /** Send everything now. Resolves true once nothing is left unsaved. */
  const flush = useCallback(async (): Promise<boolean> => {
    for (let i = 0; i < 3; i++) {
      await runRef.current()
      if (inflight.current) await inflight.current
      if (!pending.current.size) return true
      await new Promise((r) => setTimeout(r, 600))
    }
    return pending.current.size === 0
  }, [])

  /** Last-ditch save when the tab is closing: fire-and-forget keepalive requests. */
  const beacon = useCallback(() => {
    if (stopped.current) return
    for (const qid of pending.current) {
      void api.saveResponse(attemptId, qid, buildRef.current(qid), true).catch(() => {})
    }
  }, [attemptId])

  /** Nothing more may be sent: the attempt is submitted. */
  const stop = useCallback(() => {
    stopped.current = true
    window.clearTimeout(timer.current)
    pending.current.clear()
  }, [])

  useEffect(() => {
    const online = () => {
      delay.current = 2000
      if (pending.current.size) schedule(0)
    }
    window.addEventListener('online', online)
    return () => {
      window.removeEventListener('online', online)
      window.clearTimeout(timer.current)
    }
  }, [schedule])

  return useMemo(() => ({ status, queue, flush, beacon, stop }), [status, queue, flush, beacon, stop])
}
