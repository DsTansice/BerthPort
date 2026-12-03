import { useMemo, useState } from 'react'
import { CheckIcon, MonitorIcon, MoonIcon, PaletteIcon, SearchIcon, ShuffleIcon, SunIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useTheme } from '@/lib/theme-context'
import { resolveStyles, THEMES } from '@/lib/themes'
import type { ThemeSetting } from '@/types/api'

const MODES: { value: ThemeSetting['mode']; label: string; icon: typeof SunIcon }[] = [
  { value: 'light', label: '亮色', icon: SunIcon },
  { value: 'dark', label: '暗色', icon: MoonIcon },
  { value: 'system', label: '跟随系统', icon: MonitorIcon },
]

// 色块：主题在当前明暗模式下的主色、强调色、次要色、边框色
function Swatches({ name, dark }: { name: string; dark: boolean }) {
  const s = resolveStyles(name, dark)
  return (
    <span className="flex shrink-0 gap-0.5">
      {['primary', 'accent', 'secondary', 'border'].map((k) => (
        <span key={k} className="size-3 rounded-sm border border-black/10" style={{ background: s[k] }} />
      ))}
    </span>
  )
}

export function ThemeModeButtons() {
  const { mode, setTheme } = useTheme()
  return (
    <div className="bg-muted inline-flex rounded-md p-0.5">
      {MODES.map((m) => (
        <button
          key={m.value}
          type="button"
          title={m.label}
          onClick={() => setTheme({ mode: m.value })}
          className={cn(
            'flex items-center gap-1 rounded-sm px-2 py-1 text-xs',
            mode === m.value ? 'bg-background shadow-xs' : 'text-muted-foreground',
          )}
        >
          <m.icon className="size-3.5" />
          {m.label}
        </button>
      ))}
    </div>
  )
}

// 主题列表：搜索、悬停预览、点击应用
export function ThemeList({ className, columns = 1 }: { className?: string; columns?: 1 | 2 | 3 }) {
  const { name, isDark, setTheme, preview } = useTheme()
  const [keyword, setKeyword] = useState('')
  const shown = useMemo(() => {
    const kw = keyword.trim().toLowerCase()
    return kw ? THEMES.filter((t) => t.label.toLowerCase().includes(kw) || t.name.includes(kw)) : THEMES
  }, [keyword])

  const random = () => {
    const others = THEMES.filter((t) => t.name !== name)
    setTheme({ name: others[Math.floor(Math.random() * others.length)].name })
  }

  return (
    <div className="space-y-2">
      <div className="flex gap-2">
        <div className="relative flex-1">
          <SearchIcon className="text-muted-foreground absolute top-2 left-2 size-4" />
          <input
            className="border-input h-8 w-full rounded-md border bg-transparent pr-2 pl-8 text-sm outline-none"
            placeholder={`搜索 ${THEMES.length} 个主题`}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
        </div>
        <Button type="button" variant="outline" size="icon-sm" title="随机主题" onClick={random}>
          <ShuffleIcon />
        </Button>
      </div>
      <div
        className={cn(
          'grid gap-1 overflow-y-auto',
          columns === 2 && 'sm:grid-cols-2',
          columns === 3 && 'sm:grid-cols-2 xl:grid-cols-3',
          className,
        )}
        onMouseLeave={() => preview(null)}
      >
        {shown.length === 0 && <div className="text-muted-foreground p-2 text-sm">没有匹配的主题</div>}
        {shown.map((t) => (
          <button
            key={t.name}
            type="button"
            onMouseEnter={() => preview(t.name)}
            onFocus={() => preview(t.name)}
            onClick={() => {
              preview(null)
              setTheme({ name: t.name })
            }}
            className={cn(
              'hover:bg-accent flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm',
              name === t.name && 'bg-accent/60',
            )}
          >
            <Swatches name={t.name} dark={isDark} />
            <span className="flex-1 truncate">{t.label}</span>
            {name === t.name && <CheckIcon className="size-4 shrink-0" />}
          </button>
        ))}
      </div>
    </div>
  )
}

export function ThemePicker() {
  const { preview } = useTheme()
  return (
    <Popover onOpenChange={(open) => !open && preview(null)}>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="icon-sm" title="主题">
          <PaletteIcon />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-72 space-y-3">
        <ThemeList className="max-h-80" />
        <ThemeModeButtons />
        <p className="text-muted-foreground text-xs">主题来自 tweakcn，悬停预览，点击应用</p>
      </PopoverContent>
    </Popover>
  )
}
