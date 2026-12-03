import fs from 'node:fs'
import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { createLogger, defineConfig } from 'vite'

// 读取项目根目录的 .env（KEY=VALUE），与后端、Makefile 共用
function readConfigFile(file: string): Record<string, string> {
  const out: Record<string, string> = {}
  if (!fs.existsSync(file)) return out
  for (const raw of fs.readFileSync(file, 'utf8').split(/\r?\n/)) {
    const line = raw.trim().replace(/^export\s+/, '')
    const i = line.indexOf('=')
    if (!line || line.startsWith('#') || i <= 0) continue
    let value = line.slice(i + 1).trim()
    const quoted = /^(["']).*\1$/.test(value)
    value = quoted ? value.slice(1, -1) : value.replace(/\s+#.*$/, '')
    out[line.slice(0, i).trim()] = value
  }
  return out
}

const fileConfig = readConfigFile(
  process.env.BERTHPORT_CONFIG || path.resolve(import.meta.dirname, '../.env'),
)
// 优先级：环境变量 > 配置文件 > 默认值
const setting = (key: string, def: number) => Number(process.env[key] || fileConfig[key] || def)
const frontendPort = setting('FRONTEND_PORT', 5173)
const backendPort = setting('BERTHPORT_PORT', 8686)

// 刷新或关闭页面时浏览器直接断开 WebSocket，Vite 转发后端的关闭帧会报 EPIPE / ECONNRESET。
// 属于正常断开，Vite 无法关闭这类日志，这里过滤掉，其他错误照常输出
const logger = createLogger()
const logError = logger.error.bind(logger)
const DISCONNECT_CODES = new Set(['EPIPE', 'ECONNRESET'])
logger.error = (msg, options) => {
  const code = (options?.error as NodeJS.ErrnoException | undefined)?.code
  if (msg.includes('ws proxy') && code && DISCONNECT_CODES.has(code)) return
  logError(msg, options)
}

export default defineConfig({
  customLogger: logger,
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': path.resolve(import.meta.dirname, './src') },
  },
  // 主体包含 42 套主题预设（约 80KB），超过默认的 500KB 提示阈值
  build: { chunkSizeWarningLimit: 700 },
  server: {
    port: frontendPort,
    strictPort: true,
    proxy: {
      '/api': { target: `http://127.0.0.1:${backendPort}`, ws: true },
    },
  },
})
