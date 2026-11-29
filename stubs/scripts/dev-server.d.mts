export const devPort: number
export const devOrigins: RegExp
export function devServer(env?: Record<string, string | undefined>): {
  host: string
  port: number
  strictPort: boolean
  origin: string
  cors: { origin: RegExp }
}
