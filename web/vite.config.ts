import { writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const embedPlaceholder = 'Placeholder so //go:embed all:dist compiles before the UI is built.\n'

function keepEmbedPlaceholder() {
  return {
    name: 'keep-embed-placeholder',
    closeBundle() {
      writeFileSync(resolve(__dirname, '../internal/web/dist/.gitkeep'), embedPlaceholder)
    },
  }
}

export default defineConfig({
  plugins: [react(), tailwindcss(), keepEmbedPlaceholder()],
  server: {
    host: '127.0.0.1',
    port: 43123,
    proxy: {
      '/api': 'http://127.0.0.1:3001',
    },
  },
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
  },
})
