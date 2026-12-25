import react from '@vitejs/plugin-react'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'

const api = 'http://127.0.0.1:7410'

/** Diyagram kütüphanesi önizleme çerçevesine sabit adresten verilir (ADR-0020). */
const vendor: Plugin = {
  name: 'vendor',
  async generateBundle() {
    this.emitFile({ type: 'asset', fileName: 'vendor/mermaid.js', source: await this.fs.readFile('node_modules/mermaid/dist/mermaid.min.js') })
  },
}

export default defineConfig({
  plugins: [react(), vendor],
  build: { outDir: '../server/internal/webui/dist', emptyOutDir: true, assetsInlineLimit: 0, chunkSizeWarningLimit: 900 },
  server: {
    host: '127.0.0.1',
    // Servis kaynağı denetler; geliştirme sunucusu kendi adresini onunkiyle değiştirir.
    proxy: { '/api': { target: api, changeOrigin: true, headers: { origin: api } } },
  },
  test: { environment: 'jsdom', setupFiles: './src/test/setup.ts', restoreMocks: true },
})
