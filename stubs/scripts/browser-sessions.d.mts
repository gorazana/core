export declare const identityCapability: string
export declare const sessionsSetup: string
export type BrowserSessions =
  | { mode: 'open'; key?: undefined; setup?: undefined }
  | { mode: 'provider'; key: string; setup: string }
  | { mode: 'anonymous'; key: string; setup?: undefined }
export declare function browserSessions(root?: string, directories?: Record<string, string>): BrowserSessions
export declare function sessionProjects<P extends { name?: string; dependencies?: string[] }>(
  sessions: BrowserSessions,
  projects: P[],
  setupUse?: Record<string, unknown>,
): (P | { name: string; testDir: string; testMatch: RegExp; use: Record<string, unknown> })[]
