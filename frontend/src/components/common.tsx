import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from 'react'
import { CheckIcon, ChevronsUpDownIcon, CopyIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { copyText } from '@/lib/format'
import type { TagBrief } from '@/types/api'

export function PageHeader({ title, description, children }: { title: string; description?: string; children?: ReactNode }) {
  return (
    <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
        {description && <p className="text-muted-foreground mt-1 text-sm">{description}</p>}
      </div>
      {children && <div className="flex flex-wrap items-center gap-2">{children}</div>}
    </div>
  )
}

export function EmptyState({ children }: { children: ReactNode }) {
  return <div className="text-muted-foreground py-12 text-center text-sm">{children}</div>
}

export function DelayBadge({ ms }: { ms: number | null | undefined }) {
  if (ms == null) return <span className="text-muted-foreground text-xs">-</span>
  if (ms < 0) return <span className="text-destructive text-xs font-medium">超时</span>
  const color = ms < 300 ? 'text-emerald-600 dark:text-emerald-400' : ms < 800 ? 'text-amber-600 dark:text-amber-400' : 'text-orange-600 dark:text-orange-400'
  return <span className={cn('text-xs font-medium tabular-nums', color)}>{ms} ms</span>
}

export function TagChip({ tag, className }: { tag: TagBrief; className?: string }) {
  return (
    <Badge
      variant="outline"
      className={cn('gap-1 font-normal', className)}
      style={{ borderColor: tag.color || undefined }}
    >
      <span className="size-1.5 rounded-full" style={{ background: tag.color || 'currentColor' }} />
      {tag.name}
    </Badge>
  )
}

export function CopyButton({ text, label }: { text: string; label?: string }) {
  return (
    <Button variant="ghost" size="icon-xs" title="复制" onClick={() => copyText(text, label)}>
      <CopyIcon />
    </Button>
  )
}

// 多选下拉，用于标签、订阅、节点等
export function MultiSelect<T extends { id: number; name: string }>({
  items,
  value,
  onChange,
  placeholder = '请选择',
  render,
  className,
}: {
  items: T[]
  value: number[]
  onChange: (v: number[]) => void
  placeholder?: string
  render?: (item: T) => ReactNode
  className?: string
}) {
  const [keyword, setKeyword] = useState('')
  const selected = items.filter((i) => value.includes(i.id))
  const shown = keyword ? items.filter((i) => i.name.toLowerCase().includes(keyword.toLowerCase())) : items
  const toggle = (id: number) => onChange(value.includes(id) ? value.filter((v) => v !== id) : [...value, id])

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button variant="outline" className={cn('h-auto min-h-9 w-full justify-between font-normal', className)}>
          <span className="flex flex-wrap gap-1 text-left">
            {selected.length === 0 ? (
              <span className="text-muted-foreground">{placeholder}</span>
            ) : (
              selected.map((s) => <span key={s.id}>{render ? render(s) : <Badge variant="secondary">{s.name}</Badge>}</span>)
            )}
          </span>
          <ChevronsUpDownIcon className="opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-(--radix-popover-trigger-width) min-w-56 p-0" align="start">
        {items.length > 8 && (
          <div className="border-b p-2">
            <input
              className="w-full bg-transparent text-sm outline-none"
              placeholder="搜索…"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
            />
          </div>
        )}
        <div className="max-h-64 overflow-y-auto">
          <div className="p-1">
            {shown.length === 0 && <div className="text-muted-foreground p-2 text-sm">无可选项</div>}
            {shown.map((item) => (
              <label
                key={item.id}
                className="hover:bg-accent flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm"
              >
                <Checkbox checked={value.includes(item.id)} onCheckedChange={() => toggle(item.id)} />
                {render ? render(item) : item.name}
              </label>
            ))}
          </div>
        </div>
      </PopoverContent>
    </Popover>
  )
}

export function SelectedMark({ on }: { on: boolean }) {
  return <CheckIcon className={cn('size-4', on ? 'opacity-100' : 'opacity-0')} />
}

// ---------- 确认对话框 ----------

interface ConfirmOptions {
  title: string
  description?: ReactNode
  confirmText?: string
  destructive?: boolean
}

type ConfirmFn = (opts: ConfirmOptions) => Promise<boolean>

const ConfirmContext = createContext<ConfirmFn | null>(null)

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [opts, setOpts] = useState<ConfirmOptions | null>(null)
  const resolver = useRef<(v: boolean) => void>(undefined)

  const confirm = useCallback<ConfirmFn>((o) => {
    setOpts(o)
    return new Promise((resolve) => {
      resolver.current = resolve
    })
  }, [])

  const close = (v: boolean) => {
    resolver.current?.(v)
    resolver.current = undefined
    setOpts(null)
  }

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      <AlertDialog open={!!opts} onOpenChange={(open) => !open && close(false)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{opts?.title}</AlertDialogTitle>
            {opts?.description && <AlertDialogDescription asChild><div>{opts.description}</div></AlertDialogDescription>}
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={() => close(false)}>取消</AlertDialogCancel>
            <AlertDialogAction
              className={cn(opts?.destructive && 'bg-destructive hover:bg-destructive/90 text-white')}
              onClick={() => close(true)}
            >
              {opts?.confirmText ?? '确定'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </ConfirmContext.Provider>
  )
}

export function useConfirm() {
  const ctx = useContext(ConfirmContext)
  if (!ctx) throw new Error('useConfirm must be used within ConfirmProvider')
  return ctx
}

// 可搜索的单选下拉
export function SearchSelect<T extends { id: number; name: string }>({
  items,
  value,
  onChange,
  placeholder = '请选择',
  render,
}: {
  items: T[]
  value: number | undefined
  onChange: (id: number) => void
  placeholder?: string
  render?: (item: T) => ReactNode
}) {
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const current = items.find((i) => i.id === value)
  const shown = keyword ? items.filter((i) => i.name.toLowerCase().includes(keyword.toLowerCase())) : items
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button variant="outline" className="w-full justify-between font-normal">
          <span className={cn('truncate', !current && 'text-muted-foreground')}>
            {current ? (render ? render(current) : current.name) : placeholder}
          </span>
          <ChevronsUpDownIcon className="opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-(--radix-popover-trigger-width) min-w-64 p-0" align="start">
        <div className="border-b p-2">
          <input
            autoFocus
            className="w-full bg-transparent text-sm outline-none"
            placeholder="搜索…"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
        </div>
        <div className="max-h-64 overflow-y-auto">
          <div className="p-1">
            {shown.length === 0 && <div className="text-muted-foreground p-2 text-sm">无可选项</div>}
            {shown.map((item) => (
              <button
                type="button"
                key={item.id}
                className="hover:bg-accent flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm"
                onClick={() => {
                  onChange(item.id)
                  setOpen(false)
                }}
              >
                <SelectedMark on={item.id === value} />
                <span className="truncate">{render ? render(item) : item.name}</span>
              </button>
            ))}
          </div>
        </div>
      </PopoverContent>
    </Popover>
  )
}

export function Field({ label, hint, children, className }: { label: string; hint?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <div className={cn('space-y-1.5', className)}>
      <div className="text-sm font-medium">{label}</div>
      {children}
      {hint && <div className="text-muted-foreground text-xs">{hint}</div>}
    </div>
  )
}
