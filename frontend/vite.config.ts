import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// In production the built assets are served by nginx, which proxies /api to the
// Go API. In local dev, Vite mirrors that same rewrite so the app code only
// ever talks to /api.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
    },
  },
})
