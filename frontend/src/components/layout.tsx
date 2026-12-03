import { Suspense, useState } from 'react'
import { NavLink, Outlet, useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AnchorIcon,
  Loader2Icon,
  CableIcon,
  FolderTreeIcon,
  LayoutDashboardIcon,
  LogOutIcon,
  MenuIcon,
  RssIcon,
  ScrollTextIcon,
  ServerIcon,
  SettingsIcon,
  TagsIcon,
} from 'lucide-react'
import { cn } from '@/lib/utils'

import { ThemePicker } from '@/components/theme-picker'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { api } from '@/lib/api'
import { useCoreEvents } from '@/lib/core-events'
import { toastError } from '@/lib/format'

const NAV = [
  { to: '/', label: '概览', icon: LayoutDashboardIcon, end: true },
  { to: '/ports', label: '端口', icon: CableIcon },
  { to: '/nodes', label: '节点', icon: ServerIcon },
  { to: '/groups', label: '分组', icon: FolderTreeIcon },
  { to: '/subscriptions', label: '订阅', icon: RssIcon },
  { to: '/tags', label: '标签', icon: TagsIcon },
  { to: '/logs', label: '日志', icon: ScrollTextIcon },
  { to: '/settings', label: '设置', icon: SettingsIcon },
]

function Nav({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav className="flex flex-col gap-0.5 p-2">
      {NAV.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.end}
          onClick={onNavigate}
          className={({ isActive }) =>
            cn(
              'flex items-center gap-2.5 rounded-md px-3 py-2 text-sm transition-colors',
              isActive
                ? 'bg-sidebar-accent text-sidebar-accent-foreground font-medium'
                : 'text-sidebar-foreground/80 hover:bg-sidebar-accent/60',
            )
          }
        >
          <item.icon className="size-4" />
          {item.label}
        </NavLink>
      ))}
    </nav>
  )
}

function Brand() {
  return (
    <div className="flex items-center gap-2 px-4 py-4">
      <span className="bg-sidebar-primary text-sidebar-primary-foreground flex size-8 items-center justify-center rounded-lg">
        <AnchorIcon className="size-4" />
      </span>
      <div className="leading-tight">
        <div className="font-semibold">泊口</div>
        <div className="text-muted-foreground text-xs">BerthPort</div>
      </div>
    </div>
  )
}

function CoreIndicator() {
  const { connected } = useCoreEvents()
  const { data } = useQuery({ queryKey: ['core', 'status'], queryFn: api.core.status })
  const ok = data?.running && !data.last_error
  return (
    <NavLink to="/" className="text-muted-foreground flex items-center gap-2 text-xs" title={data?.last_error || undefined}>
      <span className={cn('size-2 rounded-full', !data ? 'bg-muted-foreground' : ok ? 'bg-emerald-500' : 'bg-destructive')} />
      {data ? `${data.kind} ${data.running ? '运行中' : '已停止'}` : '内核状态未知'}
      {!connected && <span className="text-amber-600">· 实时连接断开</span>}
    </NavLink>
  )
}

export function AppLayout({ passwordEnabled }: { passwordEnabled: boolean }) {
  const [open, setOpen] = useState(false)
  const qc = useQueryClient()
  const navigate = useNavigate()
  const logout = useMutation({
    mutationFn: api.auth.logout,
    onSuccess: () => {
      qc.clear()
      qc.invalidateQueries({ queryKey: ['auth'] })
      navigate('/login')
    },
    onError: toastError,
  })

  return (
    <div className="bg-background flex min-h-svh">
      <aside className="bg-sidebar text-sidebar-foreground border-sidebar-border sticky top-0 hidden h-svh w-52 shrink-0 flex-col border-r md:flex">
        <Brand />
        <Nav />
      </aside>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent side="left" className="bg-sidebar w-60 p-0">
          <SheetTitle className="sr-only">导航</SheetTitle>
          <Brand />
          <Nav onNavigate={() => setOpen(false)} />
        </SheetContent>
      </Sheet>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="bg-background/80 sticky top-0 z-10 flex h-12 items-center gap-2 border-b px-4 backdrop-blur">
          <Button variant="ghost" size="icon-sm" className="md:hidden" onClick={() => setOpen(true)}>
            <MenuIcon />
          </Button>
          <CoreIndicator />
          <div className="ml-auto flex items-center gap-1">
            <ThemePicker />
            {passwordEnabled && (
              <Button variant="ghost" size="icon-sm" title="退出登录" onClick={() => logout.mutate()}>
                <LogOutIcon />
              </Button>
            )}
          </div>
        </header>
        <main className="mx-auto w-full max-w-7xl flex-1 p-4 md:p-6">
          <Suspense fallback={<Loader2Icon className="text-muted-foreground mx-auto mt-24 size-6 animate-spin" />}>
            <Outlet />
          </Suspense>
        </main>
      </div>
    </div>
  )
}
