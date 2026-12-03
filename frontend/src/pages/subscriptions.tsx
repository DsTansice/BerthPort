import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { BrushIcon, PencilIcon, PlusIcon, RefreshCwIcon, Trash2Icon } from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'

import { EmptyState, Field, PageHeader, useConfirm } from '@/components/common'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'
import { formatBytes, formatRelative, formatTime, toastError } from '@/lib/format'
import { useSettings, useSubscriptions, useTags } from '@/lib/queries'
import type { RefreshResult, Subscription } from '@/types/api'

const refreshSummary = (r: RefreshResult) =>
  `新增 ${r.added}，更新 ${r.updated}，失效 ${r.stale}${r.duplicated ? `，与其他来源重复 ${r.duplicated}` : ''}${r.failed ? `，解析失败 ${r.failed}` : ''}`

function SubDialog({ sub, onClose }: { sub: Subscription | 'new'; onClose: () => void }) {
  const qc = useQueryClient()
  const settings = useSettings()
  const editing = sub !== 'new' ? sub : null
  const [form, setForm] = useState({
    name: editing?.name ?? '',
    url: editing?.url ?? '',
    user_agent: editing?.user_agent ?? '',
    interval: editing ? String(editing.update_interval_min) : '',
    enabled: editing?.enabled ?? true,
    auto_tag: true,
  })
  const set = (patch: Partial<typeof form>) => setForm((f) => ({ ...f, ...patch }))

  const save = useMutation({
    mutationFn: async () => {
      const input = {
        name: form.name.trim(),
        url: form.url.trim(),
        user_agent: form.user_agent.trim(),
        update_interval_min: form.interval ? Number(form.interval) : undefined,
        enabled: form.enabled,
      }
      if (editing) {
        await api.subscriptions.update(editing.id, input)
        return null
      }
      return (await api.subscriptions.create({ ...input, auto_tag: form.auto_tag })).refresh
    },
    onSuccess: (r) => {
      toast.success(r ? `已添加，${refreshSummary(r)}` : '已保存')
      qc.invalidateQueries({ queryKey: ['subscriptions'] })
      qc.invalidateQueries({ queryKey: ['nodes'] })
      qc.invalidateQueries({ queryKey: ['tags'] })
      onClose()
    },
    onError: (e) => {
      // 创建成功但首次拉取失败时，订阅已存在
      qc.invalidateQueries({ queryKey: ['subscriptions'] })
      toastError(e)
    },
  })

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{editing ? '编辑订阅' : '添加订阅'}</DialogTitle>
        </DialogHeader>
        <div className="space-y-4">
          <Field label="名称">
            <Input value={form.name} onChange={(e) => set({ name: e.target.value })} />
          </Field>
          <Field label="订阅地址">
            <Input value={form.url} onChange={(e) => set({ url: e.target.value })} placeholder="https://" />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="User-Agent" hint={`默认 ${settings.data?.['sub.default_ua'] ?? ''}`}>
              <Input value={form.user_agent} onChange={(e) => set({ user_agent: e.target.value })} />
            </Field>
            <Field label="更新间隔（分钟）" hint={`0 表示不自动更新；默认 ${settings.data?.['sub.default_interval_min'] ?? ''}`}>
              <Input value={form.interval} onChange={(e) => set({ interval: e.target.value.replace(/\D/g, '') })} />
            </Field>
          </div>
          {!editing && (
            <label className="flex items-center gap-2 text-sm">
              <Checkbox checked={form.auto_tag} onCheckedChange={(v) => set({ auto_tag: v === true })} />
              自动创建同名标签并打到订阅的节点上
            </label>
          )}
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={form.enabled} onCheckedChange={(enabled) => set({ enabled })} />
            启用自动更新
          </label>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button disabled={!form.name.trim() || !form.url.trim() || save.isPending} onClick={() => save.mutate()}>
            {editing ? '保存' : '添加并更新'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Traffic({ s }: { s: Subscription }) {
  if (s.total_bytes == null) return null
  const used = (s.upload_bytes ?? 0) + (s.download_bytes ?? 0)
  const pct = s.total_bytes > 0 ? Math.min(100, (used / s.total_bytes) * 100) : 0
  return (
    <div className="space-y-1">
      <div className="flex justify-between text-xs">
        <span>
          已用 {formatBytes(used)} / {formatBytes(s.total_bytes)}
        </span>
        {s.expire_at && <span className="text-muted-foreground">到期 {formatTime(s.expire_at).split(' ')[0]}</span>}
      </div>
      <div className="bg-muted h-1.5 overflow-hidden rounded-full">
        <div className={cn('h-full rounded-full', pct > 90 ? 'bg-destructive' : 'bg-primary')} style={{ width: `${pct}%` }} />
      </div>
    </div>
  )
}

export default function SubscriptionsPage() {
  const qc = useQueryClient()
  const confirm = useConfirm()
  const tags = useTags()
  const { data: subs = [], isPending } = useSubscriptions()
  const [editing, setEditing] = useState<Subscription | 'new' | null>(null)
  const [refreshing, setRefreshing] = useState<number[]>([])

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ['subscriptions'] })
    qc.invalidateQueries({ queryKey: ['nodes'] })
    qc.invalidateQueries({ queryKey: ['groups'] })
    qc.invalidateQueries({ queryKey: ['ports'] })
  }

  const refresh = async (s: Subscription) => {
    setRefreshing((r) => [...r, s.id])
    try {
      toast.success(`${s.name}：${refreshSummary(await api.subscriptions.refresh(s.id))}`)
    } catch (e) {
      toastError(e)
    } finally {
      setRefreshing((r) => r.filter((x) => x !== s.id))
      invalidate()
    }
  }

  const cleanStale = useMutation({
    mutationFn: (id: number) => api.subscriptions.cleanStale(id),
    onSuccess: (r) => {
      toast.success(`已清理 ${r.deleted} 个失效节点`)
      invalidate()
    },
    onError: toastError,
  })

  const remove = async (s: Subscription) => {
    let deleteNodes = false
    const ok = await confirm({
      title: `删除订阅「${s.name}」？`,
      description: (
        <label className="flex items-center gap-2">
          <Checkbox onCheckedChange={(v) => (deleteNodes = v === true)} />
          同时删除该订阅的 {s.node_count} 个节点（及绑定的端口）
        </label>
      ),
      destructive: true,
      confirmText: '删除',
    })
    if (!ok) return
    try {
      await api.subscriptions.remove(s.id, deleteNodes)
      toast.success('已删除')
      invalidate()
    } catch (e) {
      toastError(e)
    }
  }

  return (
    <>
      <PageHeader title="订阅" description="定时拉取订阅，新节点自动加入，已不存在的节点标记为失效">
        <Button size="sm" onClick={() => setEditing('new')}>
          <PlusIcon />
          添加订阅
        </Button>
      </PageHeader>

      {!isPending && subs.length === 0 && (
        <Card>
          <EmptyState>还没有订阅</EmptyState>
        </Card>
      )}
      <div className="grid gap-4 md:grid-cols-2">
        {subs.map((s) => {
          const tag = tags.data?.find((t) => t.id === s.tag_id)
          return (
            <Card key={s.id} className={cn('gap-3', !s.enabled && 'opacity-70')}>
              <CardHeader>
                <CardTitle className="truncate">{s.name}</CardTitle>
                <CardDescription className="truncate font-mono text-xs" title={s.url}>
                  {s.url}
                </CardDescription>
                <CardAction className="flex gap-0.5">
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    title="立即更新"
                    disabled={refreshing.includes(s.id)}
                    onClick={() => refresh(s)}
                  >
                    <RefreshCwIcon className={cn(refreshing.includes(s.id) && 'animate-spin')} />
                  </Button>
                  <Button variant="ghost" size="icon-sm" title="编辑" onClick={() => setEditing(s)}>
                    <PencilIcon />
                  </Button>
                  <Button variant="ghost" size="icon-sm" title="删除" onClick={() => remove(s)}>
                    <Trash2Icon />
                  </Button>
                </CardAction>
              </CardHeader>
              <CardContent className="space-y-3 text-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant="secondary">{s.node_count} 个节点</Badge>
                  {s.stale_count > 0 && (
                    <Badge variant="outline" className="text-destructive">
                      {s.stale_count} 个失效
                    </Badge>
                  )}
                  {tag && <Badge variant="outline">标签：{tag.name}</Badge>}
                  <span className="text-muted-foreground text-xs">
                    {s.enabled && s.update_interval_min > 0 ? `每 ${s.update_interval_min} 分钟更新` : '不自动更新'}
                    {' · '}
                    {formatRelative(s.last_updated_at)}
                  </span>
                </div>
                <Traffic s={s} />
                {s.last_error && (
                  <div className="bg-destructive/10 text-destructive rounded-md p-2 text-xs break-all">{s.last_error}</div>
                )}
                {s.stale_count > 0 && (
                  <Button size="xs" variant="outline" onClick={() => cleanStale.mutate(s.id)}>
                    <BrushIcon />
                    清理失效节点
                  </Button>
                )}
              </CardContent>
            </Card>
          )
        })}
      </div>

      {editing && <SubDialog sub={editing} onClose={() => setEditing(null)} />}
    </>
  )
}
