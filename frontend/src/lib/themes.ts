// 主题预设来自 tweakcn（https://github.com/jnsahaj/tweakcn，Apache-2.0）的 utils/theme-presets.ts，
// 转换为 tweakcn-presets.json。默认值、亮暗共用字段、阴影计算方式与 tweakcn 保持一致

import presets from '@/lib/tweakcn-presets.json'

export type ThemeStyles = Record<string, string>

export interface ThemePreset {
  name: string
  label: string
  light: ThemeStyles
  dark: ThemeStyles
}

// 亮暗模式共用的字段：暗色未单独设置时沿用亮色的值
const COMMON_STYLES = [
  'font-sans',
  'font-serif',
  'font-mono',
  'radius',
  'shadow-opacity',
  'shadow-blur',
  'shadow-spread',
  'shadow-offset-x',
  'shadow-offset-y',
  'letter-spacing',
  'spacing',
]

const DEFAULT_FONT_SANS =
  "ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, 'Noto Sans', sans-serif, 'Apple Color Emoji', 'Segoe UI Emoji', 'Segoe UI Symbol', 'Noto Color Emoji'"
const DEFAULT_FONT_SERIF = 'ui-serif, Georgia, Cambria, "Times New Roman", Times, serif'
const DEFAULT_FONT_MONO =
  'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace'

const DEFAULT_LIGHT: ThemeStyles = {
  background: 'oklch(1 0 0)',
  foreground: 'oklch(0.145 0 0)',
  card: 'oklch(1 0 0)',
  'card-foreground': 'oklch(0.145 0 0)',
  popover: 'oklch(1 0 0)',
  'popover-foreground': 'oklch(0.145 0 0)',
  primary: 'oklch(0.205 0 0)',
  'primary-foreground': 'oklch(0.985 0 0)',
  secondary: 'oklch(0.97 0 0)',
  'secondary-foreground': 'oklch(0.205 0 0)',
  muted: 'oklch(0.97 0 0)',
  'muted-foreground': 'oklch(0.556 0 0)',
  accent: 'oklch(0.97 0 0)',
  'accent-foreground': 'oklch(0.205 0 0)',
  destructive: 'oklch(0.577 0.245 27.325)',
  'destructive-foreground': 'oklch(1 0 0)',
  border: 'oklch(0.922 0 0)',
  input: 'oklch(0.922 0 0)',
  ring: 'oklch(0.708 0 0)',
  'chart-1': 'oklch(0.81 0.10 252)',
  'chart-2': 'oklch(0.62 0.19 260)',
  'chart-3': 'oklch(0.55 0.22 263)',
  'chart-4': 'oklch(0.49 0.22 264)',
  'chart-5': 'oklch(0.42 0.18 266)',
  radius: '0.625rem',
  sidebar: 'oklch(0.985 0 0)',
  'sidebar-foreground': 'oklch(0.145 0 0)',
  'sidebar-primary': 'oklch(0.205 0 0)',
  'sidebar-primary-foreground': 'oklch(0.985 0 0)',
  'sidebar-accent': 'oklch(0.97 0 0)',
  'sidebar-accent-foreground': 'oklch(0.205 0 0)',
  'sidebar-border': 'oklch(0.922 0 0)',
  'sidebar-ring': 'oklch(0.708 0 0)',
  'font-sans': DEFAULT_FONT_SANS,
  'font-serif': DEFAULT_FONT_SERIF,
  'font-mono': DEFAULT_FONT_MONO,
  'shadow-color': 'oklch(0 0 0)',
  'shadow-opacity': '0.1',
  'shadow-blur': '3px',
  'shadow-spread': '0px',
  'shadow-offset-x': '0',
  'shadow-offset-y': '1px',
  'letter-spacing': '0em',
  spacing: '0.25rem',
}

const DEFAULT_DARK: ThemeStyles = {
  ...DEFAULT_LIGHT,
  background: 'oklch(0.145 0 0)',
  foreground: 'oklch(0.985 0 0)',
  card: 'oklch(0.205 0 0)',
  'card-foreground': 'oklch(0.985 0 0)',
  popover: 'oklch(0.269 0 0)',
  'popover-foreground': 'oklch(0.985 0 0)',
  primary: 'oklch(0.922 0 0)',
  'primary-foreground': 'oklch(0.205 0 0)',
  secondary: 'oklch(0.269 0 0)',
  'secondary-foreground': 'oklch(0.985 0 0)',
  muted: 'oklch(0.269 0 0)',
  'muted-foreground': 'oklch(0.708 0 0)',
  accent: 'oklch(0.371 0 0)',
  'accent-foreground': 'oklch(0.985 0 0)',
  destructive: 'oklch(0.704 0.191 22.216)',
  'destructive-foreground': 'oklch(0.985 0 0)',
  border: 'oklch(0.275 0 0)',
  input: 'oklch(0.325 0 0)',
  ring: 'oklch(0.556 0 0)',
  sidebar: 'oklch(0.205 0 0)',
  'sidebar-foreground': 'oklch(0.985 0 0)',
  'sidebar-primary': 'oklch(0.488 0.243 264.376)',
  'sidebar-primary-foreground': 'oklch(0.985 0 0)',
  'sidebar-accent': 'oklch(0.269 0 0)',
  'sidebar-accent-foreground': 'oklch(0.985 0 0)',
  'sidebar-border': 'oklch(0.275 0 0)',
  'sidebar-ring': 'oklch(0.439 0 0)',
}

export const THEMES: ThemePreset[] = [
  { name: 'default', label: 'Default', light: {}, dark: {} },
  ...Object.entries(presets as Record<string, { label: string; light: ThemeStyles; dark: ThemeStyles }>).map(
    ([name, p]) => ({ name, ...p }),
  ),
]

export function findTheme(name: string): ThemePreset {
  return THEMES.find((t) => t.name === name) ?? THEMES[0]
}

// resolveStyles 合并默认值和预设，得到某个模式下的完整样式
export function resolveStyles(name: string, dark: boolean): ThemeStyles {
  const preset = findTheme(name)
  if (!dark) return { ...DEFAULT_LIGHT, ...preset.light }
  const common = Object.fromEntries(COMMON_STYLES.filter((k) => k in preset.light).map((k) => [k, preset.light[k]]))
  return { ...DEFAULT_DARK, ...common, ...preset.dark }
}

// 按 tweakcn 的算法由阴影参数生成各级阴影
function shadowVars(s: ThemeStyles): ThemeStyles {
  const { 'shadow-offset-x': x, 'shadow-offset-y': y, 'shadow-blur': blur, 'shadow-spread': spread } = s
  const opacity = parseFloat(s['shadow-opacity']) || 0
  const color = (m: number) =>
    `color-mix(in srgb, ${s['shadow-color']} ${Math.min(100, opacity * m * 100).toFixed(0)}%, transparent)`
  const first = (m: number) => `${x} ${y} ${blur} ${spread} ${color(m)}`
  const spread2 = `${(parseFloat(spread) || 0) - 1}px`
  const second = (oy: string, b: string) => `${x} ${oy} ${b} ${spread2} ${color(1)}`
  return {
    'shadow-2xs': first(0.5),
    'shadow-xs': first(0.5),
    'shadow-sm': `${first(1)}, ${second('1px', '2px')}`,
    shadow: `${first(1)}, ${second('1px', '2px')}`,
    'shadow-md': `${first(1)}, ${second('2px', '4px')}`,
    'shadow-lg': `${first(1)}, ${second('4px', '6px')}`,
    'shadow-xl': `${first(1)}, ${second('8px', '10px')}`,
    'shadow-2xl': first(2.5),
  }
}

// 系统自带或无法从 Google Fonts 加载的字体
const SYSTEM_FONTS = new Set([
  'ui-sans-serif',
  'ui-serif',
  'ui-monospace',
  'system-ui',
  'sans-serif',
  'serif',
  'monospace',
  '-apple-system',
  'georgia',
  'times new roman',
  'courier new',
  'menlo',
  'signifier',
])

// 按需从 Google Fonts 加载主题使用的字体；离线时回退到字体栈中的系统字体
function loadFonts(s: ThemeStyles) {
  for (const key of ['font-sans', 'font-serif', 'font-mono']) {
    const family = s[key]?.split(',')[0].trim().replace(/^["']|["']$/g, '')
    if (!family || SYSTEM_FONTS.has(family.toLowerCase())) continue
    const id = `bp-font-${family.replace(/\s+/g, '-').toLowerCase()}`
    if (document.getElementById(id)) continue
    const link = document.createElement('link')
    link.id = id
    link.rel = 'stylesheet'
    link.href = `https://fonts.googleapis.com/css2?family=${family.replace(/\s+/g, '+')}:wght@400;500;600;700&display=swap`
    document.head.appendChild(link)
  }
}

// 不直接写成同名 CSS 变量的字段
const SKIP_KEYS = new Set([
  'shadow-color',
  'shadow-opacity',
  'shadow-blur',
  'shadow-spread',
  'shadow-offset-x',
  'shadow-offset-y',
  'letter-spacing',
])

let appliedKeys: string[] = []

export function themeVars(name: string, dark: boolean): ThemeStyles {
  const s = resolveStyles(name, dark)
  const vars: ThemeStyles = {}
  for (const [k, v] of Object.entries(s)) if (!SKIP_KEYS.has(k)) vars[`--${k}`] = v
  for (const [k, v] of Object.entries(shadowVars(s))) vars[`--${k}`] = v
  vars['--tracking-normal'] = s['letter-spacing']
  return vars
}

// 标签页图标：与侧边栏 Logo 一致的锚图标，颜色跟随主题主色
function updateFavicon(bg: string, fg: string) {
  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">` +
    `<rect width="32" height="32" rx="7" fill="${bg}"/>` +
    `<g transform="translate(5 5) scale(0.9167)" fill="none" stroke="${fg}" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">` +
    `<path d="M12 6v16"/><path d="m19 13 2-1a9 9 0 0 1-18 0l2 1"/><path d="M9 11h6"/><circle cx="12" cy="4" r="2"/></g></svg>`
  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }
  link.type = 'image/svg+xml'
  link.href = `data:image/svg+xml,${encodeURIComponent(svg)}`
}

export function applyThemeVars(name: string, dark: boolean) {
  const root = document.documentElement
  root.classList.toggle('dark', dark)
  for (const k of appliedKeys) root.style.removeProperty(k)
  const vars = themeVars(name, dark)
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, v)
  appliedKeys = Object.keys(vars)
  const styles = resolveStyles(name, dark)
  loadFonts(styles)
  updateFavicon(styles.primary, styles['primary-foreground'])
}
