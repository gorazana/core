import {readFileSync,writeFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url));
const t=JSON.parse(readFileSync(root+'tokens.json','utf8'));
export function contrast(a,b){const luminance=hex=>{const rgb=hex.replace('#','').match(/../g).map(x=>parseInt(x,16)/255).map(c=>c<=.04045?c/12.92:((c+.055)/1.055)**2.4);return rgb[0]*.2126+rgb[1]*.7152+rgb[2]*.0722};const x=luminance(a),y=luminance(b);return(Math.max(x,y)+.05)/(Math.min(x,y)+.05)}
const pairs=[];
for(const surface of ['canvas','surface','sidebar','chrome','rail-bg','card','home-bg','glass-solid','dock-bg'])for(const fg of ['ink','muted','faint','accent','secondary'])pairs.push([fg,surface,4.5,'normal text']);
for(const surface of ['canvas','surface','dock-bg'])pairs.push(['dock-line',surface,3,'dock boundary']);
for(const name of ['success','warning','danger','info'])pairs.push([name,name+'-soft',4.5,'status text']);
pairs.push(['on-brand','brand',4.5,'primary button text'],['on-secondary','secondary',4.5,'secondary fill text'],['secondary','secondary-soft',4.5,'secondary text'],['chrome-ink','chrome-bg',4.5,'shell chrome text'],['chrome-muted','chrome-bg',4.5,'shell chrome muted text'],['chrome-accent','chrome-bg',3,'shell focus ring'],['stroke','surface',3,'control boundary'],['accent','surface',3,'focus on surface'],['accent','canvas',3,'focus on canvas']);
pairs.push(['chrome-ink','chrome-bg-deep',4.5,'top bar text'],['chrome-muted','chrome-bg-deep',4.5,'top bar muted text'],['chrome-accent','chrome-bg-deep',3,'top bar focus ring'],['on-chrome-badge','chrome-badge',4.5,'shell count text'],['chrome-badge','chrome-bg',3,'shell count pill'],['chrome-alert','chrome-bg-deep',3,'bell unread dot']);
for(const trend of ['trend-good','trend-bad','trend-neutral'])for(const surface of ['card','surface'])pairs.push([trend,surface,4.5,'metric trend']);
for(const tone of ['blue','amber','green','purple','stone','rose','teal'])pairs.push([`tile-${tone}-ink`,`tile-${tone}-bg`,4.5,'launcher tile icon']);
pairs.push(['accent','soft',4.5,'primary tone tile icon']);
for(const fg of ['ink','muted','accent'])pairs.push([fg,'site-band',4.5,'public site band text']);
for(const fg of ['ink','muted'])pairs.push([fg,'soft',4.5,'public site accent band text']);
// W4-DARK: chart marks (chart-mark alias) and chart axes / swatch borders (chart-axis, stroke) on panels.
for(const surface of ['surface','card'])pairs.push(['accent',surface,3,'chart mark'],['stroke',surface,3,'chart axis and swatch border']);
// W4-AUTH: the sign-in brand panel (brand-panel* aliases) is a chrome-bg to chrome-bg-deep gradient.
for(const surface of ['chrome-bg','chrome-bg-deep'])for(const fg of ['chrome-ink','chrome-muted','chrome-accent'])pairs.push([fg,surface,4.5,'brand panel text']);
// ST-S3: schedule designer drop states. Each state's mark and text on its own fill; the valid and
// invalid inks as the border of a blocked (grey) cell; every state ink as a boundary on the grid surface.
for(const state of ['valid','invalid','blocked'])pairs.push([`schedule-cell-${state}-ink`,`schedule-cell-${state}-bg`,4.5,'schedule cell state mark and text'],[`schedule-cell-${state}-ink`,'surface',3,'schedule cell state boundary']);
for(const edge of ['valid','invalid'])pairs.push([`schedule-cell-${edge}-ink`,'schedule-cell-blocked-bg',3,'blocked schedule cell border']);
// N24: Highlight uses opaque semantic surfaces. Verify the entire message,
// the inline heading/icon and the outline boundary in every brand palette.
for (const [tone, surface] of [['muted','sidebar'],['info','info-soft'],['success','success-soft'],['warning','warning-soft'],['danger','danger-soft'],['accent','soft']]) {
  pairs.push(['ink',surface,4.5,'highlight message'],[tone,surface,4.5,'highlight heading/icon'],[tone,'surface',4.5,'highlight outline heading'],[tone,'surface',3,'highlight outline boundary']);
}
const variants=Object.entries(t.modes).flatMap(([mode,values])=>[[mode,values],...Object.entries(t.palettes||{}).filter(([name])=>name!==t.defaultPalette).map(([name,palette])=>[`${mode}/${name}`,{...values,...palette[mode]}])]);
export const results=variants.flatMap(([mode,values])=>pairs.map(([foreground,background,minimum,use])=>{const ratio=contrast(values[foreground],values[background]);return{mode,foreground,background,foregroundHex:values[foreground],backgroundHex:values[background],use,permitted:true,ratio:Number(ratio.toFixed(3)),minimum,pass:ratio>=minimum}}));
const decorative=[];
const report={standard:'WCAG2.2 contrast arithmetic; normal text4.5:1 and control/focus boundary3:1',scope:'Opaque documented token pairs only. No full accessibility certification. Alpha compositing, images, host application interactions, font rendering and other WCAG criteria are not covered.',results,decorative};
if(process.argv.includes('--write'))writeFileSync(root+'docs/contrast-results.json',JSON.stringify(report,null,2)+'\n');
if(process.argv[1]===fileURLToPath(import.meta.url)){for(const r of results.filter(x=>!x.pass))console.error(`${r.mode} ${r.foreground}/${r.background}: ${r.ratio} < ${r.minimum}`);console.log(`${results.filter(x=>x.pass).length}/${results.length} documented pairs pass.`);if(results.some(x=>x.permitted&&!x.pass))process.exitCode=1;}
