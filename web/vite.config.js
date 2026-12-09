import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

// 构建产物输出到 Go 的 internal/ui/dist，由 ECopyAPI 直接托管（单二进制 Web 界面）
export default defineConfig({
  plugins: [vue()],
  base: '/',
  build: {
    outDir: fileURLToPath(new URL('../internal/ui/dist', import.meta.url)),
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    // 开发代理目标：默认本机 8088，与 EA 的 API_URL 默认端口一致，
    // 确保 web 与 EA 打到同一个后端实例（否则数据写在这、查在那，互不共享）。
    // 若后端不在 8088（如 docker 默认 8080 或远程 VPS），用环境变量覆盖：
    //   VITE_PROXY_TARGET=http://localhost:8080 npm run dev
    proxy: {
      '/api': process.env.VITE_PROXY_TARGET || 'http://localhost:8088',
      '/metrics': process.env.VITE_PROXY_TARGET || 'http://localhost:8088',
      '/ea': process.env.VITE_PROXY_TARGET || 'http://localhost:8088',
    },
  },
})
