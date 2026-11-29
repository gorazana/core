import { existsSync } from 'node:fs'
import { resolve } from 'node:path'
import { moduleAliases } from './scripts/module-discovery.mjs'
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./vitest.setup.ts'],
    include: [
      'core/resources/js/**/*.test.{ts,tsx}',
      'modules/**/resources/js/**/*.test.{ts,tsx}',
    ],
    exclude: [
      'node_modules/**',
      'public/**',
      'core/resources/brand/**',
      'modules/examples/**',
      'catalogue/**',
    ],
  },
  resolve: {
    alias: moduleAliases(),
    // Keep linked tests next to this application's React and test runtime.
    preserveSymlinks: existsSync(resolve(__dirname, '.gorazana-testbench')),
  },
})
