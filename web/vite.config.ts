import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

const api = 'http://127.0.0.1:7410'

export default defineConfig({
  plugins: [react()],
  build: { outDir: '../server/internal/webui/dist', emptyOutDir: true, assetsInlineLimit: 0, chunkSizeWarningLimit: 900 },
  server: {
    host: '127.0.0.1',
    // Servis kaynağı denetler; geliştirme sunucusu kendi adresini onunkiyle değiştirir.
    proxy: { '/api': { target: api, changeOrigin: true, headers: { origin: api } } },
  },
  test: { environment: 'jsdom', setupFiles: './src/test/setup.ts', restoreMocks: true },
})
