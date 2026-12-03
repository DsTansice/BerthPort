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

// 超过该时间没有收到任何数据（服务端每 20 秒发一次心跳）则认为连接已断开，主动重连
const IDLE_TIMEOUT = 60000

// 通过流式 HTTP（SSE 格式，/api/v1/events）订阅内核状态和日志；断线后自动重连。
// 用 fetch 读取响应流，网页版（http）和桌面端（mygo:// 协议）共用
export function CoreEventsProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient()
  const [connected, setConnected] = useState(false)
  const [logs, setLogs] = useState<LogEntry[]>([])
  const retry = useRef(0)

  useEffect(() => {
    let ctrl: AbortController | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    let stopped = false

    api.core
      .logs()
      .then((l) => setLogs(l ?? []))
      .catch(() => {})

    const handle = (data: string) => {
      try {
        const ev = JSON.parse(data) as { type: string; data: unknown }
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

    const connect = async () => {
      ctrl = new AbortController()
      const signal = ctrl.signal
      let idle: ReturnType<typeof setTimeout> | undefined
      const resetIdle = () => {
        clearTimeout(idle)
        idle = setTimeout(() => ctrl?.abort(), IDLE_TIMEOUT)
      }
      try {
        const res = await fetch('/api/v1/events', { signal, headers: { Accept: 'text/event-stream' } })
        if (!res.ok || !res.body) throw new Error(`HTTP ${res.status}`)
        retry.current = 0
        setConnected(true)
        resetIdle()

        const reader = res.body.getReader()
        const decoder = new TextDecoder()
        let buf = ''
        for (;;) {
          const { value, done } = await reader.read()
          if (done) break
          resetIdle()
          buf += decoder.decode(value, { stream: true })
          // 事件以空行分隔；以冒号开头的行是心跳注释
          let i: number
          while ((i = buf.indexOf('\n\n')) >= 0) {
            const block = buf.slice(0, i)
            buf = buf.slice(i + 2)
            const data = block
              .split('\n')
              .filter((l) => l.startsWith('data:'))
              .map((l) => l.slice(5).trimStart())
              .join('\n')
            if (data) handle(data)
          }
        }
      } catch {
        // 连接失败、被中止或服务端关闭，统一走重连
      } finally {
        clearTimeout(idle)
      }
      setConnected(false)
      if (stopped) return
      const delay = Math.min(30000, 1000 * 2 ** retry.current++)
      timer = setTimeout(connect, delay)
    }
    connect()

    return () => {
      stopped = true
      clearTimeout(timer)
      ctrl?.abort()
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
