import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangleIcon, CableIcon, FolderTreeIcon, RotateCwIcon, RssIcon, ServerIcon } from 'lucide-react'

import { PageHeader } from '@/components/common'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { api } from '@/lib/api'
import { formatRelative, formatTime, toastError } from '@/lib/format'
import { useGroups, useSubscriptions } from '@/lib/queries'

function Stat({ to, icon: Icon, label, value, sub }: { to: string; icon: typeof CableIcon; label: string; value: number | string; sub?: string }) {
  return (
    <Link to={to}>
      <Card className="hover:border-primary/50 gap-2 py-4 transition-colors">
        <CardContent className="flex items-center gap-3 px-4">
          <span className="bg-primary/10 text-primary flex size-10 items-center justify-center rounded-lg">
            <Icon className="size-5" />
          </span>
          <div>
            <div className="text-muted-foreground text-xs">{label}</div>
            <div className="text-2xl font-semibold tabular-nums">{value}</div>
            {sub && <div className="text-muted-foreground text-xs">{sub}</div>}
          </div>
        </CardContent>
      </Card>
    </Link>
  )
}

export default function DashboardPage() {
  const qc = useQueryClient()
  const status = useQuery({ queryKey: ['core', 'status'], queryFn: api.core.status })
  const ports = useQuery({ queryKey: ['ports'], queryFn: api.ports.list })
  const nodes = useQuery({ queryKey: ['nodes', 'count'], queryFn: () => api.nodes.list({ size: 1 }) })
  const groups = useGroups()
  const subs = useSubscriptions()
  const info = useQuery({ queryKey: ['system'], queryFn: api.system })

  const restart = useMutation({
    mutationFn: api.core.restart,
    onSuccess: (s) => qc.setQueryData(['core', 'status'], s),
    onError: toastError,
  })

  const portList = ports.data ?? []
  const running = portList.filter((p) => p.status.state === 'running').length
  const failed = portList.filter((p) => p.status.state === 'error')
  const subErrors = (subs.data ?? []).filter((s) => s.last_error)
  const st = status.data

  return (
    <>
      <PageHeader title="概览" description="内核运行状态与资源统计" />

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat to="/ports" icon={CableIcon} label="端口" value={portList.length} sub={`${running} 个运行中`} />
        <Stat to="/nodes" icon={ServerIcon} label="节点" value={nodes.data?.total ?? '-'} />
        <Stat to="/groups" icon={FolderTreeIcon} label="分组" value={groups.data?.length ?? '-'} />
        <Stat to="/subscriptions" icon={RssIcon} label="订阅" value={subs.data?.length ?? '-'} />
      </div>

      <div className="mt-4 grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              内核
              {st && (
                <Badge variant={st.running ? 'default' : 'destructive'}>{st.running ? '运行中' : '已停止'}</Badge>
              )}
            </CardTitle>
            <CardDescription>修改节点、分组、端口后会自动下发配置</CardDescription>
          </CardHeader>
          <CardContent className="space-y-2 text-sm">
            <Row label="类型">{st?.kind ?? '-'}</Row>
            <Row label="版本">{st?.version || '-'}</Row>
            <Row label="启动时间">{formatTime(st?.started_at)}</Row>
            <Row label="最近下发">{formatRelative(st?.applied_at)}</Row>
            {st?.last_error && (
              <div className="bg-destructive/10 text-destructive rounded-md p-2 text-xs break-all">{st.last_error}</div>
            )}
            <div className="pt-2">
              <Button size="sm" variant="outline" disabled={restart.isPending} onClick={() => restart.mutate()}>
                <RotateCwIcon className={restart.isPending ? 'animate-spin' : ''} />
                重启内核
              </Button>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>需要注意</CardTitle>
            <CardDescription>启动失败的端口和更新失败的订阅</CardDescription>
          </CardHeader>
          <CardContent className="space-y-2 text-sm">
            {failed.length === 0 && subErrors.length === 0 && <div className="text-muted-foreground">一切正常</div>}
            {failed.map((p) => (
              <Link key={p.id} to="/ports" className="hover:bg-accent flex items-start gap-2 rounded-md p-1.5">
                <AlertTriangleIcon className="text-destructive mt-0.5 size-4 shrink-0" />
                <span>
                  端口 <b className="tabular-nums">{p.port}</b>（{p.target_name}）：
                  <span className="text-muted-foreground">{p.status.error}</span>
                </span>
              </Link>
            ))}
            {subErrors.map((s) => (
              <Link key={s.id} to="/subscriptions" className="hover:bg-accent flex items-start gap-2 rounded-md p-1.5">
                <AlertTriangleIcon className="mt-0.5 size-4 shrink-0 text-amber-500" />
                <span>
                  订阅 <b>{s.name}</b>：<span className="text-muted-foreground">{s.last_error}</span>
                </span>
              </Link>
            ))}
          </CardContent>
        </Card>
      </div>

      {info.data && (
        <p className="text-muted-foreground mt-6 text-xs">
          BerthPort {info.data.version} · 数据库 {info.data.db_type} · 数据目录 {info.data.data_dir}
        </p>
      )}
    </>
  )
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex justify-between gap-4">
      <span className="text-muted-foreground">{label}</span>
      <span className="truncate">{children}</span>
    </div>
  )
}
