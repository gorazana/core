import test from 'node:test';
import assert from 'node:assert/strict';
import {existsSync,readFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url));
const read=p=>readFileSync(root+p,'utf8');
test('foundation runtime and source files are present',()=>{for(const p of ['tokens.css','tokens.json','base.css','recipes.css','source/tokens.source.json'])assert.ok(existsSync(root+p),p+' must exist')});
test('both modes define the same complete semantic token set',()=>{
 const t=JSON.parse(read('tokens.json'));
 const light=Object.keys(t.modes.light).sort(), dark=Object.keys(t.modes.dark).sort();
 assert.deepEqual(dark,light,'light and dark must define the same tokens');
 for(const name of ['canvas','surface','ink','muted','line','stroke','accent','brand','on-brand','secondary','success','warning','danger','info','chrome-bg','chrome-ink','shadow-rgb'])assert.ok(light.includes(name),name);
 for(const name of ['layout-topbar-height','layout-sidebar-width','layout-sidebar-rail','layout-side-panel','layout-content-max','font-body','radius-control','shadow-panel','space-4'])assert.ok(Object.hasOwn(t.scales,name),name);
 assert.ok(!JSON.stringify(t).match(/garnet|gold|ivory/i),'no product-specific palette names');
});
test('all token references resolve without cycles',()=>{
 const t=JSON.parse(read('tokens.json'));
 for(const mode of ['light','dark']){
 const tokens={...t.scales,...t.density.compact,...t.aliases,...t.modes[mode]};
 const walk=(key,trail=[])=>{assert.ok(Object.hasOwn(tokens,key),'missing '+key);assert.ok(!trail.includes(key),'cycle '+[...trail,key]);for(const [,ref]of String(tokens[key]).matchAll(/var\(--ui-([\w-]+)/g))walk(ref,[...trail,key]);};
 Object.keys(tokens).forEach(key=>walk(key));
 }
});
test('system, explicit themes, reduced motion and forced colours are provided',()=>{
 const css=read('tokens.css');for(const rule of ['prefers-color-scheme: dark','data-ui-theme="system"','.dark:not([data-ui-theme])','data-ui-theme="light"','prefers-reduced-motion: reduce','forced-colors: active','data-ui-density="comfortable"'])assert.ok(css.includes(rule),rule);
 assert.match(css,/:where\(:root, \.dark, \[data-ui-theme\]\) \{\n  --ui-primary:/,'aliases rebind in nested theme scopes');
});
test('opt-in base and recipes avoid application layout and print takeover',()=>{
 for(const p of ['base.css','recipes.css'])assert.ok(existsSync(root+p),p+' missing');
 const css=read('base.css')+read('recipes.css');
 assert.doesNotMatch(css,/body\s*>|#app|100vh|100dvh|@page|\[data-print-surface\]/);
 for(const name of ['ui-button','ui-field','ui-card','ui-table','ui-badge','ui-alert','ui-tabs','ui-dialog'])assert.ok(css.includes('.'+name),name);
 assert.match(css,/forced-colors: active/);assert.match(css,/prefers-reduced-motion: reduce/);
});
test('documented semantic foreground/background contrast pairs pass',async()=>{
 const {results,contrast}=await import('../scripts/contrast.mjs');
 assert.equal(contrast('#000000','#ffffff'),21);
 assert.equal(contrast('#ffffff','#ffffff'),1);
 for(const pair of results.filter(x=>x.permitted))assert.ok(pair.pass,JSON.stringify(pair));
 assert.ok(results.every(x=>x.pass),'every documented pair passes in both modes');
});
