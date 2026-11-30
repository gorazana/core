import fs from 'node:fs'
import crypto from 'node:crypto'
import assert from 'node:assert/strict'

const input = fs.readFileSync(new URL('../input/tokens.source.json', import.meta.url), 'utf8')
const t = JSON.parse(input)
const vars = values => Object.entries(values).map(([k,v]) => `--ui-${k}:${v};`).join('')
assert.deepEqual(Object.keys(t.modes.light).sort(), Object.keys(t.modes.dark).sort())
const semantic = {
  background:'canvas', foreground:'ink', card:'surface', 'card-foreground':'ink',
  popover:'surface', 'popover-foreground':'ink', primary:'brand', 'primary-foreground':'on-brand',
  secondary:'secondary-soft', 'secondary-foreground':'secondary', muted:'chrome',
  'muted-foreground':'muted', accent:'soft', 'accent-foreground':'ink', destructive:'danger',
  border:'line', input:'stroke', ring:'focus', radius:'radius-control',
}
const all = {...t.scales, ...t.aliases, ...t.modes.light, ...t.density.compact}
for (const source of Object.values(semantic)) assert.ok(source in all, `missing token ${source}`)
const bridge = Object.entries(semantic).map(([key, source]) => `--ui-kit-${key}:var(--ui-${source});`).join('')
let css = `/* Generated from input/tokens.source.json. Do not edit. */\n:root{${vars(all)}${bridge}}\n`
css += `[data-ui-theme="dark"]{${vars(t.modes.dark)}}\n`
css += `@media(prefers-color-scheme:dark){:root:not([data-ui-theme="light"]):not([data-ui-theme="dark"]){${vars(t.modes.dark)}}}\n`
for (const [name, values] of Object.entries(t.density)) css += `[data-ui-density="${name}"]{${vars(values)}}\n`
for (const [name, modes] of Object.entries(t.palettes)) {
  css += `[data-ui-palette="${name}"]{${vars(modes.light)}}\n`
  css += `[data-ui-palette="${name}"][data-ui-theme="dark"]{${vars(modes.dark)}}\n`
  css += `@media(prefers-color-scheme:dark){[data-ui-palette="${name}"]:not([data-ui-theme="light"]):not([data-ui-theme="dark"]){${vars(modes.dark)}}}\n`
}
const reduced = Object.fromEntries(Object.keys(t.scales).filter(k => k.startsWith('duration-') || k.startsWith('motion-')).map(k => [k, k.startsWith('duration-') ? '0ms' : '0']))
css += `@media(prefers-reduced-motion:reduce){:root{${vars(reduced)}}}\n[data-motion="reduced"]{${vars(reduced)}}\n`
css += `@media(forced-colors:active){:root,[data-ui-theme],[data-ui-palette]{${vars(t.forcedColors)}}}\n`
// Bounded, kit-owned virtual-row geometry: static classes, never runtime style injection.
for (let n=0;n<=50;n++) css += `[data-ui-gap="${n}"]{height:calc(var(--ui-control-height) * ${n});}\n`
css += '[data-ui-gap="0"]{display:none}\n'
fs.mkdirSync(new URL('../src/generated', import.meta.url), {recursive:true})
const target = new URL('../src/generated/tokens.css', import.meta.url)
if (process.argv.includes('--check')) assert.equal(fs.readFileSync(target,'utf8'),css,'generated token drift')
else fs.writeFileSync(target,css)
fs.writeFileSync(new URL('../input/token-mapping.json', import.meta.url), JSON.stringify({sourceSha256:crypto.createHash('sha256').update(input).digest('hex'),source:'gorazana/core@a4247e69f41e46cfbc94a18b292ff4597340e894:resources/brand/styles/source/tokens.source.json',mapping:semantic,modes:Object.keys(t.modes),palettes:Object.keys(t.palettes),density:Object.keys(t.density)},null,2)+'\n')
console.log('Token bridge generated and references validated.')
