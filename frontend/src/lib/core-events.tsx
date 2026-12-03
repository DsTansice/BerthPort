import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'

import { api } from '@/lib/api'
import type { CoreStatus, LogEntry } from '@/types/api'

const MAX_LOGS = 1000

interface CoreEvents {
  connected: boolean
  logs: LogEntry[]
  clearLogs: () => void
}

const CoreEventsContext = createContext<CoreEvents>({ connected: false, logs: [], clearLogs: () => {} })

// 通过 WebSocket 订阅内核状态和日志；断线后自动重连
export function CoreEventsProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient()
  const [connected, setConnected] = useState(false)
  const [logs, setLogs] = useState<LogEntry[]>([])
  const retry = useRef(0)

  useEffect(() => {
    let ws: WebSocket | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    let stopped = false

    api.core
      .logs()
      .then((l) => setLogs(l ?? []))
      .catch(() => {})

    const connect = () => {
      const proto = location.protocol === 'https:' ? 'wss' : 'ws'
      ws = new WebSocket(`${proto}://${location.host}/api/v1/ws`)
      ws.onopen = () => {
        retry.current = 0
        setConnected(true)
      }
      ws.onmessage = (e) => {
        try {
          const ev = JSON.parse(e.data) as { type: string; data: unknown }
          if (ev.type === 'core.status') {
            qc.setQueryData(['core', 'status'], ev.data as CoreStatus)
            // 端口运行状态随内核状态变化
            qc.invalidateQueries({ queryKey: ['ports'] })
          } else if (ev.type === 'core.log') {
            setLogs((prev) => {
              const next = [...prev, ev.data as LogEntry]
              return next.length > MAX_LOGS ? next.slice(-MAX_LOGS) : next
            })
          }
        } catch {
          // 忽略无法解析的消息
        }
      }
      ws.onclose = () => {
        setConnected(false)
        if (stopped) return
        const delay = Math.min(30000, 1000 * 2 ** retry.current++)
        timer = setTimeout(connect, delay)
      }
    }
    connect()

    return () => {
      stopped = true
      clearTimeout(timer)
      ws?.close()
    }
  }, [qc])

  return (
    <CoreEventsContext.Provider value={{ connected, logs, clearLogs: () => setLogs([]) }}>
      {children}
    </CoreEventsContext.Provider>
  )
}

export function useCoreEvents() {
  return useContext(CoreEventsContext)
}
