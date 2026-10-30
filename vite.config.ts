import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    // 开发时把接口转发给 Go 后端（go run ./cmd/gitsync serve，默认 :8686）
    proxy: {
      '/api': { target: process.env.GITSYNC_API ?? 'http://127.0.0.1:8686', changeOrigin: false },
    },
  },
})
