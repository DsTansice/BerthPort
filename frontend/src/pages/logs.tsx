import { useEffect, useMemo, useRef, useState } from 'react'
import { ArrowDownToLineIcon, Trash2Icon } from 'lucide-react'
import { cn } from '@/lib/utils'

import { PageHeader } from '@/components/common'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useCoreEvents } from '@/lib/core-events'

const LEVELS = ['debug', 'info', 'warning', 'error'] as const
const levelRank = (l: string) => {
  const i = LEVELS.indexOf(l.toLowerCase().replace(/^warn$/, 'warning') as (typeof LEVELS)[number])
  return i < 0 ? 1 : i
}
const LEVEL_COLOR: Record<string, string> = {
  debug: 'text-muted-foreground',
  info: 'text-sky-600 dark:text-sky-400',
  warning: 'text-amber-600 dark:text-amber-400',
  error: 'text-destructive',
}

export default function LogsPage() {
  const { logs, connected, clearLogs } = useCoreEvents()
  const [level, setLevel] = useState<string>('info')
  const [keyword, setKeyword] = useState('')
  const [follow, setFollow] = useState(true)
  const boxRef = useRef<HTMLDivElement>(null)

  const shown = useMemo(() => {
    const min = levelRank(level)
    const kw = keyword.toLowerCase()
    return logs.filter((l) => levelRank(l.level) >= min && (!kw || l.msg.toLowerCase().includes(kw)))
  }, [logs, level, keyword])

  useEffect(() => {
    if (follow && boxRef.current) boxRef.current.scrollTop = boxRef.current.scrollHeight
  }, [shown, follow])

  return (
    <>
      <PageHeader title="日志" description="内核与订阅更新的实时日志">
        <Badge variant={connected ? 'secondary' : 'destructive'}>{connected ? '实时' : '连接断开'}</Badge>
      </PageHeader>
      <div className="mb-3 flex flex-wrap gap-2">
        <Select value={level} onValueChange={setLevel}>
          <SelectTrigger className="w-32">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {LEVELS.map((l) => (
              <SelectItem key={l} value={l}>
                {l} 及以上
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Input className="w-56" placeholder="过滤关键字" value={keyword} onChange={(e) => setKeyword(e.target.value)} />
        <Button variant={follow ? 'secondary' : 'outline'} size="sm" className="h-9" onClick={() => setFollow((f) => !f)}>
          <ArrowDownToLineIcon />
          自动滚动
        </Button>
        <Button variant="outline" size="sm" className="h-9" onClick={clearLogs}>
          <Trash2Icon />
          清空
        </Button>
      </div>
      <Card className="py-0">
        <div
          ref={boxRef}
          className="h-[calc(100svh-15rem)] min-h-80 overflow-y-auto p-3 font-mono text-xs leading-relaxed"
          onWheel={(e) => e.deltaY < 0 && setFollow(false)}
        >
          {shown.length === 0 && <div className="text-muted-foreground">暂无日志</div>}
          {shown.map((l, i) => (
            <div key={i} className="break-all whitespace-pre-wrap">
              <span className="text-muted-foreground">{new Date(l.time).toLocaleTimeString('zh-CN', { hour12: false })}</span>{' '}
              <span className={cn('inline-block w-14 uppercase', LEVEL_COLOR[l.level.toLowerCase()] ?? '')}>{l.level}</span>{' '}
              {l.msg}
            </div>
          ))}
        </div>
      </Card>
    </>
  )
}
