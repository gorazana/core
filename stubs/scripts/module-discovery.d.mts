export const projectRoot: string
export const reservedNames: string[]
export const examplesGroup: string
export const moduleInclude: string
export const examplesExclude: string
export function moduleDirectories(root?: string): Record<string, string>
export function discoverModules(root?: string): string[]
export function moduleAliases(root?: string): Record<string, string>
export function syncModules(root?: string): string[]
export const sharedCoreTypes: string[]
