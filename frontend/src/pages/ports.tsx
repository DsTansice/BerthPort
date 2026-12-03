import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CopyIcon,
  DicesIcon,
  GaugeIcon,
  GlobeIcon,
  LayersIcon,
  LockIcon,
  MonitorIcon,
  MoreHorizontalIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
} from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'

import { EmptyState, Field, MultiSelect, PageHeader, SearchSelect, useConfirm } from '@/components/common'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { api } from '@/lib/api'
import { copyText, PROTOCOL_LABELS, toastError } from '@/lib/format'
import { useAllNodes, useGroups, useSettings } from '@/lib/queries'
import type { PortBinding, PortInput } from '@/types/api'

type LanChoice = 'inherit' | 'local' | 'lan'

const lanToChoice = (v: boolean | null | undefined): LanChoice => (v == null ? 'inherit' : v ? 'lan' : 'local')
const choiceToLan = (c: LanChoice): boolean | null => (c === 'inherit' ? null : c === 'lan')

function StatusDot({ p }: { p: PortBinding }) {
  const { state, error } = p.status
  const [color, label] = {
    running: ['bg-emerald-500', '运行中'],
    error: ['bg-destructive', error || '启动失败'],
    pending: ['bg-amber-400 animate-pulse', '正在下发配置'],
    disabled: ['bg-muted-foreground/40', '已停用'],
  }[state]
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className={cn('inline-block size-2.5 rounded-full', color)} />
      </TooltipTrigger>
      <TooltipContent className="max-w-xs">{label}</TooltipContent>
    </Tooltip>
  )
}

// 目标选择：节点 / 分组
function TargetSelect({
  type,
  id,
  onChange,
}: {
  type: 'node' | 'group'
  id: number | undefined
  onChange: (type: 'node' | 'group', id: number | undefined) => void
}) {
  const nodes = useAllNodes()
  const groups = useGroups()
  return (
    <div className="flex gap-2">
      <RadioGroup
        className="flex shrink-0 gap-3"
        value={type}
        onValueChange={(v) => onChange(v as 'node' | 'group', undefined)}
      >
        <label className="flex items-center gap-1.5 text-sm">
          <RadioGroupItem value="node" />
          节点
        </label>
        <label className="flex items-center gap-1.5 text-sm">
          <RadioGroupItem value="group" />
          分组
        </label>
      </RadioGroup>
      <div className="min-w-0 flex-1">
        {type === 'node' ? (
          <SearchSelect
            items={nodes.data ?? []}
            value={id}
            onChange={(v) => onChange('node', v)}
            placeholder="选择节点"
            render={(n) => (
              <span>
                {n.name} <span className="text-muted-foreground text-xs">{PROTOCOL_LABELS[n.protocol]}</span>
              </span>
            )}
          />
        ) : (
          <SearchSelect
            items={groups.data ?? []}
            value={id}
            onChange={(v) => onChange('group', v)}
            placeholder="选择分组"
            render={(g) => (
              <span>
                {g.name} <span className="text-muted-foreground text-xs">{g.member_count} 个节点</span>
              </span>
            )}
          />
        )}
      </div>
    </div>
  )
}

function LanRadio({ value, onChange, globalLan }: { value: LanChoice; onChange: (v: LanChoice) => void; globalLan?: boolean }) {
  return (
    <RadioGroup className="flex flex-wrap gap-4" value={value} onValueChange={(v) => onChange(v as LanChoice)}>
      <label className="flex items-center gap-1.5 text-sm">
        <RadioGroupItem value="inherit" />
        跟随全局（{globalLan ? '局域网' : '仅本机'}）
      </label>
      <label className="flex items-center gap-1.5 text-sm">
        <RadioGroupItem value="local" />
        仅本机
      </label>
      <label className="flex items-center gap-1.5 text-sm">
        <RadioGroupItem value="lan" />
        局域网
      </label>
    </RadioGroup>
  )
}

function PortDialog({ port, onClose }: { port: PortBinding | 'new'; onClose: () => void }) {
  const qc = useQueryClient()
  const settings = useSettings()
  const editing = port !== 'new' ? port : null
  const [form, setForm] = useState({
    name: editing?.name ?? '',
    port: editing ? String(editing.port) : '',
    target_type: editing?.target_type ?? ('node' as 'node' | 'group'),
    target_id: editing?.target_id as number | undefined,
    lan: lanToChoice(editing?.listen_lan),
    auth_user: editing?.auth_user ?? '',
    auth_pass: editing?.auth_pass ?? '',
    udp: editing?.udp ?? true,
    enabled: editing?.enabled ?? true,
  })
  const [portHint, setPortHint] = useState<{ ok: boolean; text: string } | null>(null)
  const set = (patch: Partial<typeof form>) => setForm((f) => ({ ...f, ...patch }))

  const checkPort = async (v: string) => {
    const n = Number(v)
    if (!v || !Number.isInteger(n)) return setPortHint(null)
    try {
      const r = await api.ports.check(n, editing?.id)
      setPortHint(r.available ? { ok: true, text: '端口可用' } : { ok: false, text: r.reason ?? '端口不可用' })
    } catch (e) {
      setPortHint({ ok: false, text: (e as Error).message })
    }
  }
  const randomPort = async () => {
    try {
      const { port } = await api.ports.suggest()
      set({ port: String(port) })
      setPortHint({ ok: true, text: '端口可用' })
    } catch (e) {
      toastError(e)
    }
  }

  const save = useMutation({
    mutationFn: () => {
      if (!form.target_id) throw new Error('请选择绑定目标')
      const input: PortInput = {
        name: form.name.trim(),
        port: form.port ? Number(form.port) : undefined,
        target_type: form.target_type,
        target_id: form.target_id,
        listen_lan: choiceToLan(form.lan),
        auth_user: form.auth_user.trim(),
        auth_pass: form.auth_pass,
        udp: form.udp,
        enabled: form.enabled,
      }
      return editing ? api.ports.update(editing.id, input) : api.ports.create(input)
    },
    onSuccess: (p) => {
      toast.success(editing ? '已保存' : `已创建端口 ${p.port}`)
      qc.invalidateQueries({ queryKey: ['ports'] })
      onClose()
    },
    onError: toastError,
  })

  const lanEffective = form.lan === 'inherit' ? settings.data?.['port.listen_lan'] : form.lan === 'lan'
  const authRequired = lanEffective && settings.data?.['port.require_auth_on_lan']

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{editing ? `编辑端口 ${editing.port}` : '新建端口'}</DialogTitle>
        </DialogHeader>
        <div className="space-y-4">
          <Field label="绑定目标">
            <TargetSelect
              type={form.target_type}
              id={form.target_id}
              onChange={(t, id) => set({ target_type: t, target_id: id })}
            />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field
              label="端口"
              hint={
                portHint ? (
                  <span className={portHint.ok ? 'text-emerald-600' : 'text-destructive'}>{portHint.text}</span>
                ) : (
                  '留空则随机分配'
                )
              }
            >
              <div className="flex gap-1">
                <Input
                  inputMode="numeric"
                  placeholder="随机"
                  value={form.port}
                  onChange={(e) => {
                    set({ port: e.target.value.replace(/\D/g, '') })
                    setPortHint(null)
                  }}
                  onBlur={(e) => checkPort(e.target.value)}
                />
                <Button type="button" variant="outline" size="icon" title="随机端口" onClick={randomPort}>
                  <DicesIcon />
                </Button>
              </div>
            </Field>
            <Field label="备注名">
              <Input value={form.name} onChange={(e) => set({ name: e.target.value })} placeholder="可选" />
            </Field>
          </div>
          <Field label="监听范围">
            <LanRadio value={form.lan} onChange={(lan) => set({ lan })} globalLan={settings.data?.['port.listen_lan']} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="用户名" hint={authRequired ? '开放局域网时必须设置认证' : '留空表示无需认证'}>
              <Input value={form.auth_user} onChange={(e) => set({ auth_user: e.target.value })} autoComplete="off" />
            </Field>
            <Field label="密码">
              <Input
                type="password"
                value={form.auth_pass}
                onChange={(e) => set({ auth_pass: e.target.value })}
                autoComplete="new-password"
              />
            </Field>
          </div>
          <div className="flex gap-6">
            <label className="flex items-center gap-2 text-sm">
              <Switch checked={form.udp} onCheckedChange={(udp) => set({ udp })} />
              UDP 转发
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Switch checked={form.enabled} onCheckedChange={(enabled) => set({ enabled })} />
              启用
            </label>
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button disabled={save.isPending} onClick={() => save.mutate()}>
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function BatchCreateDialog({ onClose }: { onClose: () => void }) {
  const qc = useQueryClient()
  const nodes = useAllNodes()
  const groups = useGroups()
  const settings = useSettings()
  const [type, setType] = useState<'node' | 'group'>('node')
  const [ids, setIds] = useState<number[]>([])
  const [mode, setMode] = useState<'random' | 'sequential'>('random')
  const [start, setStart] = useState('')
  const [lan, setLan] = useState<LanChoice>('inherit')
  const [user, setUser] = useState('')
  const [pass, setPass] = useState('')

  const save = useMutation({
    mutationFn: () =>
      api.ports.batchCreate({
        target_type: type,
        target_ids: ids,
        mode,
        start_port: mode === 'sequential' ? Number(start) : undefined,
        listen_lan: choiceToLan(lan),
        auth_user: user.trim(),
        auth_pass: pass,
      }),
    onSuccess: (list) => {
      toast.success(`已创建 ${list.length} 个端口`)
      qc.invalidateQueries({ queryKey: ['ports'] })
      onClose()
    },
    onError: toastError,
  })

  const items: { id: number; name: string }[] = type === 'node' ? (nodes.data ?? []) : (groups.data ?? [])
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>批量创建端口</DialogTitle>
        </DialogHeader>
        <div className="space-y-4">
          <Field label="目标类型">
            <RadioGroup
              className="flex gap-4"
              value={type}
              onValueChange={(v) => {
                setType(v as 'node' | 'group')
                setIds([])
              }}
            >
              <label className="flex items-center gap-1.5 text-sm">
                <RadioGroupItem value="node" />
                节点
              </label>
              <label className="flex items-center gap-1.5 text-sm">
                <RadioGroupItem value="group" />
                分组
              </label>
            </RadioGroup>
          </Field>
          <Field label={`选择${type === 'node' ? '节点' : '分组'}（${ids.length}）`}>
            <div className="flex gap-2">
              <MultiSelect items={items} value={ids} onChange={setIds} placeholder="可多选" />
              <Button variant="outline" onClick={() => setIds(items.map((i) => i.id))}>
                全选
              </Button>
            </div>
          </Field>
          <Field label="端口分配">
            <div className="flex items-center gap-4">
              <RadioGroup className="flex gap-4" value={mode} onValueChange={(v) => setMode(v as 'random' | 'sequential')}>
                <label className="flex items-center gap-1.5 text-sm">
                  <RadioGroupItem value="random" />
                  随机
                </label>
                <label className="flex items-center gap-1.5 text-sm">
                  <RadioGroupItem value="sequential" />
                  从指定端口起连续
                </label>
              </RadioGroup>
              {mode === 'sequential' && (
                <Input className="w-28" placeholder="起始端口" value={start} onChange={(e) => setStart(e.target.value.replace(/\D/g, ''))} />
              )}
            </div>
          </Field>
          <Field label="监听范围">
            <LanRadio value={lan} onChange={setLan} globalLan={settings.data?.['port.listen_lan']} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="用户名">
              <Input value={user} onChange={(e) => setUser(e.target.value)} autoComplete="off" />
            </Field>
            <Field label="密码">
              <Input type="password" value={pass} onChange={(e) => setPass(e.target.value)} autoComplete="new-password" />
            </Field>
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button disabled={ids.length === 0 || save.isPending} onClick={() => save.mutate()}>
            创建 {ids.length} 个端口
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export default function PortsPage() {
  const qc = useQueryClient()
  const confirm = useConfirm()
  const { data: ports = [], isPending } = useQuery({ queryKey: ['ports'], queryFn: api.ports.list })
  const [editing, setEditing] = useState<PortBinding | 'new' | null>(null)
  const [batchOpen, setBatchOpen] = useState(false)
  const [selected, setSelected] = useState<number[]>([])
  const [testing, setTesting] = useState<Record<number, string>>({})

  const sorted = useMemo(() => [...ports].sort((a, b) => a.port - b.port), [ports])
  const refresh = () => qc.invalidateQueries({ queryKey: ['ports'] })

  const batch = useMutation({
    mutationFn: ({ ids, action }: { ids: number[]; action: 'enable' | 'disable' | 'delete' }) => api.ports.batch(ids, action),
    onSuccess: () => {
      setSelected([])
      refresh()
    },
    onError: toastError,
  })

  const remove = async (ids: number[]) => {
    const ok = await confirm({
      title: `删除 ${ids.length} 个端口？`,
      description: '端口会立即停止监听。',
      destructive: true,
      confirmText: '删除',
    })
    if (ok) batch.mutate({ ids, action: 'delete' })
  }

  const test = async (p: PortBinding) => {
    setTesting((t) => ({ ...t, [p.id]: '测试中…' }))
    try {
      const r = await api.ports.test(p.id)
      setTesting((t) => ({ ...t, [p.id]: r.ok ? `${r.delay_ms} ms` : r.error || `HTTP ${r.status}` }))
      if (!r.ok) toast.error(`端口 ${p.port} 测试失败：${r.error || `HTTP ${r.status}`}`)
    } catch (e) {
      setTesting((t) => ({ ...t, [p.id]: '失败' }))
      toastError(e)
    }
  }

  const allChecked = sorted.length > 0 && selected.length === sorted.length

  return (
    <>
      <PageHeader title="端口" description="每个端口同时支持 HTTP 与 SOCKS5 代理，绑定到一个节点或分组">
        {selected.length > 0 && (
          <>
            <span className="text-muted-foreground text-sm">已选 {selected.length}</span>
            <Button size="sm" variant="outline" onClick={() => batch.mutate({ ids: selected, action: 'enable' })}>
              启用
            </Button>
            <Button size="sm" variant="outline" onClick={() => batch.mutate({ ids: selected, action: 'disable' })}>
              停用
            </Button>
            <Button size="sm" variant="outline" className="text-destructive" onClick={() => remove(selected)}>
              删除
            </Button>
          </>
        )}
        <Button size="sm" variant="outline" onClick={() => setBatchOpen(true)}>
          <LayersIcon />
          批量创建
        </Button>
        <Button size="sm" onClick={() => setEditing('new')}>
          <PlusIcon />
          新建端口
        </Button>
      </PageHeader>

      <Card className="py-0">
        {!isPending && sorted.length === 0 ? (
          <EmptyState>还没有端口。先导入节点，然后为节点或分组创建端口。</EmptyState>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    checked={allChecked}
                    onCheckedChange={(v) => setSelected(v ? sorted.map((p) => p.id) : [])}
                  />
                </TableHead>
                <TableHead className="w-24">端口</TableHead>
                <TableHead>目标</TableHead>
                <TableHead className="hidden md:table-cell">监听</TableHead>
                <TableHead className="hidden lg:table-cell">代理地址</TableHead>
                <TableHead className="w-24">测试</TableHead>
                <TableHead className="w-16 text-right">启用</TableHead>
                <TableHead className="w-10" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {sorted.map((p) => (
                <TableRow key={p.id} className={cn(!p.enabled && 'opacity-60')}>
                  <TableCell>
                    <Checkbox
                      checked={selected.includes(p.id)}
                      onCheckedChange={(v) => setSelected((s) => (v ? [...s, p.id] : s.filter((x) => x !== p.id)))}
                    />
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-2">
                      <StatusDot p={p} />
                      <span className="font-mono font-medium">{p.port}</span>
                    </div>
                    {p.name && <div className="text-muted-foreground text-xs">{p.name}</div>}
                  </TableCell>
                  <TableCell className="max-w-64">
                    <div className="flex items-center gap-1.5">
                      <Badge variant="secondary" className="shrink-0">
                        {p.target_type === 'node' ? '节点' : '分组'}
                      </Badge>
                      <span className="truncate">{p.target_name || <span className="text-destructive">目标不存在</span>}</span>
                    </div>
                    {p.group_now_node_name && (
                      <div className="text-muted-foreground truncate text-xs">当前：{p.group_now_node_name}</div>
                    )}
                    {p.status.state === 'error' && (
                      <div className="text-destructive truncate text-xs" title={p.status.error}>
                        {p.status.error}
                      </div>
                    )}
                  </TableCell>
                  <TableCell className="hidden md:table-cell">
                    <div className="flex items-center gap-1.5 text-sm">
                      {p.effective_lan ? <GlobeIcon className="size-3.5" /> : <MonitorIcon className="size-3.5" />}
                      {p.effective_lan ? '局域网' : '本机'}
                      {p.auth_user && <LockIcon className="text-muted-foreground size-3.5" aria-label="已设置认证" />}
                    </div>
                  </TableCell>
                  <TableCell className="hidden lg:table-cell">
                    <div className="flex gap-1">
                      <Button variant="outline" size="xs" onClick={() => copyText(p.proxy_http, '已复制 HTTP 代理地址')}>
                        <CopyIcon />
                        HTTP
                      </Button>
                      <Button variant="outline" size="xs" onClick={() => copyText(p.proxy_socks5, '已复制 SOCKS5 代理地址')}>
                        <CopyIcon />
                        SOCKS5
                      </Button>
                    </div>
                  </TableCell>
                  <TableCell>
                    <Button variant="ghost" size="xs" disabled={p.status.state !== 'running'} onClick={() => test(p)}>
                      <GaugeIcon />
                      <span className="tabular-nums">{testing[p.id] ?? '测试'}</span>
                    </Button>
                  </TableCell>
                  <TableCell className="text-right">
                    <Switch
                      checked={p.enabled}
                      onCheckedChange={(v) => batch.mutate({ ids: [p.id], action: v ? 'enable' : 'disable' })}
                    />
                  </TableCell>
                  <TableCell>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="ghost" size="icon-sm">
                          <MoreHorizontalIcon />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onClick={() => setEditing(p)}>
                          <PencilIcon />
                          编辑
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => copyText(p.proxy_http, '已复制 HTTP 代理地址')}>
                          <CopyIcon />
                          复制 HTTP 地址
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => copyText(p.proxy_socks5, '已复制 SOCKS5 代理地址')}>
                          <CopyIcon />
                          复制 SOCKS5 地址
                        </DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem variant="destructive" onClick={() => remove([p.id])}>
                          <Trash2Icon />
                          删除
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>

      {editing && <PortDialog port={editing} onClose={() => setEditing(null)} />}
      {batchOpen && <BatchCreateDialog onClose={() => setBatchOpen(false)} />}
    </>
  )
}
