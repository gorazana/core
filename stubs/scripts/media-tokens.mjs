import {readFileSync} from 'node:fs'

const source = new URL('../core/resources/brand/styles/source/tokens.source.json', import.meta.url)
export function breakpointTokens() {
  const tokens = JSON.parse(readFileSync(source, 'utf8')).breakpoints
  if (!tokens || typeof tokens !== 'object' || Array.isArray(tokens)) throw new Error('Missing design breakpoint tokens')
  for (const [name,value] of Object.entries(tokens)) {
    if (!/^[a-z][a-z-]*$/.test(name) || typeof value !== 'string' || !/^(?:\d+(?:\.\d+)?|\.\d+)(?:rem|px)$/.test(value)) throw new Error('Invalid breakpoint token: '+name)
  }
  return tokens
}

export function resolveBreakpointParams(params,tokens=breakpointTokens()) {
  const result = params.replace(/\bbreakpoint\(\s*([a-z][a-z-]*)\s*\)/g,(_,name)=>{
    if (!Object.hasOwn(tokens,name)) throw new Error('Unknown breakpoint token: '+name)
    return tokens[name]
  })
  if (/\bbreakpoint\s*\(/.test(result)) throw new Error('Invalid breakpoint expression: '+params)
  return result
}

/** CSS custom properties cannot be evaluated in a media/container query.
 * Compile these fixed design tokens to ordinary browser-supported queries. */
export function mediaTokens() {
  const tokens = breakpointTokens()
  return {postcssPlugin:'starter-media-tokens',AtRule(at){
    if (!['media','container'].includes(at.name) || !/\bbreakpoint\s*\(/.test(at.params)) return
    try { at.params=resolveBreakpointParams(at.params,tokens) }
    catch(error){throw at.error(error.message,{plugin:'starter-media-tokens'})}
  }}
}
