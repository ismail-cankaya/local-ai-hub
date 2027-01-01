import react from '@vitejs/plugin-react'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'

const api = 'http://127.0.0.1:7410'

/** Kapalı çerçevelerin kütüphaneleri sabit adresten verilir (ADR-0020). */
const vendor: Plugin = {
  name: 'vendor',
  async generateBundle() {
    // Python kapalı çerçeveye bellekten verilir (ADR-0030).
    for (const name of ['pyodide.mjs', 'pyodide.asm.mjs', 'pyodide.asm.wasm', 'python_stdlib.zip', 'pyodide-lock.json']) {
      this.emitFile({ type: 'asset', fileName: `vendor/pyodide/${name}`, source: await this.fs.readFile(`node_modules/pyodide/${name}`) })
    }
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
  // Süreler bilgisayar başka işle yüklüyken de yetsin; takılan test yine kırılır.
  test: { environment: 'jsdom', setupFiles: './src/test/setup.ts', restoreMocks: true, testTimeout: 60_000 },
})
