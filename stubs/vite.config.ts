import { moduleAliases } from './scripts/module-discovery.mjs'
import { devServer } from './scripts/dev-server.mjs'
import { brandAwareLogger } from './scripts/build-logger.mjs'
import { defineConfig, type PluginOption, type ViteDevServer } from 'vite'
import react from '@vitejs/plugin-react'
import { resolve } from 'path'
import { existsSync, writeFileSync, rmSync } from 'fs'

// goravelHot writes public/hot with the dev-server URL while `vite` runs (and
// removes it on exit), Laravel-style. The Go backend reads that file and loads
// assets from the dev server (HMR) instead of the production manifest — so
// `go run .` needs no VITE_DEV_URL env var during development.
function goravelHot(): PluginOption {
  const hotFile = resolve(__dirname, 'public/hot')
  const clean = () => {
    try {
      rmSync(hotFile)
    } catch {
      // hot file already gone
    }
  }

  return {
    name: 'goravel-hot',
    apply: 'serve',
    configureServer(server: ViteDevServer) {
      const write = () => {
        const { https, host, port } = server.config.server
        const proto = https ? 'https' : 'http'
        const hostname = typeof host === 'string' ? host : 'localhost'
        writeFileSync(hotFile, `${proto}://${hostname}:${port ?? 5173}`)
      }

      server.httpServer?.once('listening', write)
      process.on('SIGINT', () => {
        clean()
        process.exit()
      })
      process.on('SIGTERM', () => {
        clean()
        process.exit()
      })
      process.on('exit', clean)
    },
  }
}

export default defineConfig(({ command }) => ({
  // Assets are served from /build in production (see routes static mapping) but
  // from the dev server root in development.
  base: command === 'build' ? '/build/' : '/',
  // /brand/ URLs are served by Go at runtime; only that one expected warning is
  // silenced (scripts/build-logger.mjs). All other warnings still print.
  customLogger: brandAwareLogger(),
  plugins: [react(), goravelHot()],
  root: '.',
  // Goravel serves ./public itself; outDir lives inside it, so disable Vite's
  // public dir copy to avoid the overlap warning and recursive copies.
  publicDir: false,
  build: {
    outDir: 'public/build',
    manifest: true,
    // UI-LOAD-01: interface shapes used as CSS masks are always inlined, so a
    // masked element never waits on (or paints before) a separate request,
    // whatever the artwork's size. Other assets keep Vite's default limit.
    assetsInlineLimit: (file: string) => (/\/core\/resources\/(styles\/glyphs|brand\/icons)\/[^/]+\.svg$/.test(file) ? true : undefined),
    rollupOptions: {
      input: 'core/resources/js/app.tsx',
      output: {
        // Keep the shared runtime separate from the application shell and
        // its existing lazy Inertia page imports. React and its renderer
        // must stay together (one runtime); Inertia and its dependencies
        // form the other stable vendor chunk. No pages are assigned here.
        manualChunks(id) {
          const path = id.replace(/\\/g, '/')
          // Classify the actual resolved modules, including CommonJS proxies.
          // Assign the shared CommonJS helper with React so vendor imports
          // only flow towards the runtime, never back towards Inertia.
          if (path.includes('commonjsHelpers.js') ||
              /\/node_modules\/(?:react|react-dom|scheduler)\//.test(path)) return 'vendor-react'
          if (/\/node_modules\/(?:@inertiajs|@jridgewell|es-toolkit|laravel-precognition)\//.test(path)) return 'vendor-inertia'
        },
      },
    },
  },
  // Private by default: loopback listener and loopback CORS origins only
  // (SEC-024, scripts/dev-server.mjs).
  server: devServer(),
  resolve: {
    alias: moduleAliases(),
    // Linked testbench packages use the application's frontend dependencies.
    preserveSymlinks: existsSync(resolve(__dirname, '.gorazana-testbench')),
  },
}))
