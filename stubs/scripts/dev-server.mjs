// Development-server network policy (SEC-024). Vite's dev server can read
// and transform project files, so it stays private by default: it listens
// on the loopback name only and answers cross-origin requests only from
// loopback origins, including tenant hosts such as acme.localhost:3000.
// Exposing it on a network (`vite --host`, VITE_DEV_HOST) is an explicit
// operator choice; never expose it to untrusted networks.
//
// VITE_DEV_HOST    bind address (default localhost). A wildcard bind
//                  (0.0.0.0, ::) keeps the asset origin on localhost.
// VITE_DEV_ORIGIN  the origin browsers load assets from, when it is not
//                  http://<host>:5173 (for example over a LAN name).
// VITE_DEV_ALLOWED_ORIGINS  comma-separated exact extra origins allowed by
//                  CORS, for tenant dev domains outside *.localhost
//                  (for example http://acme.test:3000).

export const devPort = 5173

// The same origins Vite allows by default: localhost and *.localhost,
// 127.0.0.1 and [::1], on any port.
export const devOrigins = /^https?:\/\/(?:(?:[^:]+\.)?localhost|127\.0\.0\.1|\[::1\])(?::\d+)?$/

const wildcards = new Set(['0.0.0.0', '::', '[::]', '*'])

// originHost is how a bind host appears in a URL: wildcards become
// localhost and IPv6 literals are bracketed.
export function originHost(host) {
  if (wildcards.has(host)) return 'localhost'
  if (host.includes(':') && !host.startsWith('[')) return `[${host}]`
  return host
}

export function devServer(env = process.env) {
  const host = env.VITE_DEV_HOST || 'localhost'
  const extra = (env.VITE_DEV_ALLOWED_ORIGINS || '').split(',').map((o) => o.trim()).filter((o) => /^https?:\/\/[^/\s]+$/.test(o))
  return {
    host,
    port: devPort,
    strictPort: true,
    origin: env.VITE_DEV_ORIGIN || `http://${originHost(host)}:${devPort}`,
    cors: { origin: extra.length ? [devOrigins, ...extra] : devOrigins },
  }
}
