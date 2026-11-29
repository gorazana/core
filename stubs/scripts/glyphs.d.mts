export const ALIASES: Record<string, string>
export function glyphs(root?: string): Map<string, string>
export function iconNames(root?: string): Set<string>
export function css(root?: string): string
export function references(root?: string): { glyphs: Map<string, string>; icons: Map<string, string>; goIcons: Map<string, string>; defined: Set<string> }
export function missing(): string[]
