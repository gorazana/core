import { resolve } from 'node:path'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  root: resolve(__dirname, '../..'),
  cacheDir: resolve(__dirname, '.vite'),
  resolve: { alias: { vitest: resolve(__dirname, 'node_modules/vitest') } },
  test: {
    environment: 'node',
    include: ['resources/js/lib/ui/**/*.test.ts', 'ui/examples/generated/**/*.test.ts'],
  },
})
