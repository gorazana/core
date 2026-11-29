// CSS AST, not line regex: declarations can be multiline and contain comments.
import postcss from 'postcss'
import { resolveBreakpointParams } from './media-tokens.mjs'

const colourNames = new Set(('aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen').split(' '))
const dimensions = /(?<![\w.-])[-+]?(?:\d*\.)?\d+(?:px|r?em|ex|ch|lh|rlh|cap|ic|(?:[sld]?v)(?:w|h|i|b|min|max)|cm|mm|in|pt|pc|q)\b/gi
const nonzero = value => [...value.matchAll(dimensions)].map(m=>m[0]).filter(v=>parseFloat(v)!==0)
const colorProperties = /(?:color|background|border|outline|shadow|fill|stroke|decoration|filter|^--)/i
const stripStringsAndUrls = value => value.replace(/url\((?:[^()"'\\]|\\.|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')*\)/gi,' ').replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'/g,' ')
export function cssFindings(source, file) {
  let root
  try { root = postcss.parse(source,{from:file}) } catch(error) {
    return [{file,line:error.line||1,column:error.column||1,rule:'css-parse',message:error.reason||String(error)}]
  }
  const out=[]
  const emit=(node,rule,message)=>out.push({file,line:node.source?.start.line||1,column:node.source?.start.column||1,rule,message})
  root.walkDecls(decl=>{
    // Leave token references intact (including any literal fallback); remove
    // token names so digits in e.g. --ui-space-4 are not mistaken for lengths.
    const value=stripStringsAndUrls(decl.value).replace(/--[\w-]+/g,'')
    const lengths=nonzero(value)
    if(lengths.length) emit(decl,'css-token-size',decl.prop+': literal '+[...new Set(lengths)].join(', ')+'; use canonical tokens')
    if(colorProperties.test(decl.prop)) {
      const hex=[...value.matchAll(/#[0-9a-f]{3,8}\b/gi)].map(m=>m[0])
      const named=(value.match(/\b[a-z]+\b/gi)||[]).filter(word=>colourNames.has(word.toLowerCase()))
      const functions=[...value.matchAll(/\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\s*\(/gi)].map(m=>m[0])
      const colors=[...new Set([...hex,...named,...functions])]
      if(colors.length) emit(decl,'css-token-colour',decl.prop+': literal '+colors.join(', ')+'; use canonical tokens')
    }
    if(/^(?:font-family|font-weight|line-height|font-size|z-index|gap|row-gap|column-gap|padding(?:-.+)?|margin(?:-.+)?|inset(?:-.+)?|top|right|bottom|left|width|height|min-width|max-width|min-height|max-height|border-radius|opacity|flex-basis|letter-spacing)$/.test(decl.prop) && /^(?:[-+]?(?:\d*\.)?\d+)(?:\s+[-+]?(?:\d*\.)?\d+)*$/.test(value.trim()) && value.trim().split(/\s+/).some(v=>Number(v)!==0)) emit(decl,'css-token-value',decl.prop+': literal '+decl.value+'; use canonical tokens')
    if(decl.prop==='font-family' && !decl.value.includes('var(--ui-') && !/^(?:inherit|initial|unset|revert|revert-layer)$/.test(decl.value)) emit(decl,'css-token-font',decl.prop+': use canonical font token')
  })
  root.walkAtRules(/^(media|container)$/, at=>{
    if (/\bbreakpoint\s*\(/.test(at.params)) {
      try { resolveBreakpointParams(at.params) }
      catch(error) { emit(at,'css-breakpoint-token',error.message) }
    }
    const lengths=nonzero(at.params)
    if(lengths.length) emit(at,'css-breakpoint','@'+at.name+': literal breakpoint '+[...new Set(lengths)].join(', ')+'; reconcile with shared breakpoints')
  })
  return out
}
