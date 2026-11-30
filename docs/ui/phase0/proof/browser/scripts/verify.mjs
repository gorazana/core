import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { chromium } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'

const base=process.env.PHASE0_BASE_URL??'http://127.0.0.1:4389'
const evidence=new URL('../../../evidence/',import.meta.url)
fs.mkdirSync(evidence,{recursive:true})
const results={startedAt:new Date().toISOString(),environment:{node:process.version,cpu:os.cpus()[0]?.model,logicalCPUs:os.cpus().length,totalMemory:os.totalmem(),load:os.loadavg(),platform:os.platform(),browser:'Chromium',network:'loopback; no emulated network delay',cpuThrottle:1,concurrency:1,protocol:'closed-loop alternating variants; server 20 warmups and 120 samples per variant; browser 20 cold contexts per variant'},gates:[],serverSamples:{described:[],handwritten:[]},browserSamples:{described:[],handwritten:[]},interactionSamples:{described:[],handwritten:[]},styling:{}}
results.environment.availableParallelism=os.availableParallelism()
results.environment.browserDistribution=process.env.PHASE0_BROWSER_DISTRIBUTION??'Playwright-managed Chromium'
for(const [key,file] of Object.entries({cpuQuota:'/sys/fs/cgroup/cpu.max',memoryLimit:'/sys/fs/cgroup/memory.max',effectiveCPUs:'/sys/fs/cgroup/cpuset.cpus.effective'})){try{results.environment[key]=fs.readFileSync(file,'utf8').trim()}catch{results.environment[key]='unavailable'}}
const check=(name,pass,details={})=>{results.gates.push({name,pass:Boolean(pass),...details});console.log(`${pass?'PASS':'FAIL'} ${name}`)}
const stats=values=>{const v=[...values].sort((a,b)=>a-b);return {n:v.length,min:v[0],median:v[Math.floor(v.length/2)],p95:v[Math.ceil(v.length*.95)-1],max:v.at(-1)}}
const headers=(variant,partial=false)=>({'X-Inertia':'true',...(partial?{'X-Inertia-Partial-Component':variant==='described'?'Described':'Handwritten','X-Inertia-Partial-Data':'data'}:{})})
async function get(variant,query='',partial=false,extra={}){const response=await fetch(`${base}/bench/${variant}${query}`,{headers:{...headers(variant,partial),...extra}});assert.equal(response.status,200);const text=await response.text();return {response,text,json:JSON.parse(text)}}
async function openReady(page,route,errors=[]) {
 try {
  await page.goto(`${base}${route}`)
  await page.waitForFunction(()=>window.uiProofReady!==undefined)
 } catch(error) {
  results.browserFailure={route,pageErrors:errors,state:await page.evaluate(()=>({ready:window.uiProofReady,errors:window.uiProofErrors,csp:window.uiProofCSP,initialDataScripts:document.querySelectorAll('script[data-page="app"][type="application/json"]').length,appChildren:document.querySelector('#app')?.childElementCount,body:document.body.innerHTML.slice(0,1500)})).catch(e=>({diagnosticError:String(e)}))}
  throw error
 }
}

try {
 const fixture=await (await fetch(`${base}/fixture`)).json();results.fixture=fixture
 check('one-million-row-fixture',fixture.count===1000000&&fixture.isolationFixtureCount===1,fixture)
 check('indexed-keyset-queries',Object.values(fixture.plans).every(p=>p.some(s=>s.includes('SEARCH')&&s.includes('INDEX'))),{plans:fixture.plans})
 const first=await get('described');const manual=await get('handwritten')
 check('equivalent-query-results',JSON.stringify(first.json.props.data)===JSON.stringify(manual.json.props.data))
 check('bounded-server-page',first.json.props.data.data.rows.length===50&&first.json.props.data.data.pagination.limit===50)
 const projected=await get('described','?cursor=900000&status=paused&columns=name,status',true)
 check('deep-keyset-and-visible-projection',projected.json.props.data.data.rows.length===50&&projected.json.props.data.data.rows[0].id>900000&&projected.json.props.data.data.rows.every(r=>r.status==='paused'&&!('email'in r)&&!('hidden_notes'in r)&&r.name!=='Other organization'))
 const last=await get('described','?cursor=999937&status=active',true)
 check('filtered-last-page-has-no-phantom-next',last.json.props.data.data.rows.length===50&&!('nextCursor'in last.json.props.data.data.pagination))
 const bad=await fetch(`${base}/bench/described?columns=hidden_notes`,{headers:headers('described')});check('projection-allowlist',bad.status===400)
 const partial=await get('described','',true);const manualPartial=await get('handwritten','',true)
 check('data-only-partial-response',JSON.stringify(Object.keys(partial.json.props))==='["data"]'&&JSON.stringify(partial.json.props)===JSON.stringify(manualPartial.json.props))
 const definition=await fetch(`${base}/definitions/records`);const etag=definition.headers.get('etag');await definition.text()
 const cached=await fetch(`${base}/definitions/records`,{headers:{'If-None-Match':etag}})
 check('schema-etag-304',cached.status===304&&(await cached.text())==='')
 const revisit=await get('described','',false,{'X-Gorazana-Schema-ETag':etag})
 check('cached-schema-omitted-on-revisit',!('definition'in revisit.json.props)&&revisit.json.props.definitionETag===etag)
 check('atomic-data-and-controls-envelope',partial.json.props.data.schemaRef.id===first.json.props.definition.ref.id&&Array.isArray(partial.json.props.data.controls.page)&&Array.isArray(partial.json.props.data.fieldErrors))
 results.payloads={described:{raw:Buffer.byteLength(first.text),gzip:gzipSync(first.text).length},handwritten:{raw:Buffer.byteLength(manual.text),gzip:gzipSync(manual.text).length},partialPropsRaw:Buffer.byteLength(JSON.stringify(partial.json.props)),partialPropsGzip:gzipSync(JSON.stringify(partial.json.props)).length}
 check('initial-schema-payload-overhead',results.payloads.described.gzip-results.payloads.handwritten.gzip<=4096,{gzipDelta:results.payloads.described.gzip-results.payloads.handwritten.gzip})
 const exportAbort=new AbortController();const streamed=await fetch(`${base}/export`,{signal:exportAbort.signal});const reader=streamed.body.getReader();let exported='';while(exported.split('\n').length<10){const {value,done}=await reader.read();if(done)break;exported+=Buffer.from(value).toString()};exportAbort.abort();check('streaming-export-first-rows',streamed.headers.get('content-type')==='text/csv'&&exported.startsWith('id,name,status\n')&&exported.includes('Record 0000001'))
 for(let i=0;i<140;i++)for(const variant of i%2?['described','handwritten']:['handwritten','described']){
   const cursor=i%2?900000:0;const status=i%3?'active':'paused'
   const response=await get(variant,`?cursor=${cursor}&status=${status}`,false)
   const duration=Number(response.response.headers.get('server-timing').match(/dur=([\d.]+)/)[1])
   if(i>=20)results.serverSamples[variant].push(duration)
 }
 results.serverSummary=Object.fromEntries(Object.entries(results.serverSamples).map(([k,v])=>[k,stats(v)]))
 results.serverWarmSamples={described:[],handwritten:[]}
 for(let i=0;i<120;i++)for(const variant of i%2?['described','handwritten']:['handwritten','described']){
   const response=await get(variant,`?cursor=${i%2?900000:0}&status=${i%3?'active':'paused'}`,true)
   results.serverWarmSamples[variant].push(Number(response.response.headers.get('server-timing').match(/dur=([\d.]+)/)[1]))
 }
 results.serverWarmSummary=Object.fromEntries(Object.entries(results.serverWarmSamples).map(([k,v])=>[k,stats(v)]))
 const allowedServer=Math.max(results.serverSummary.handwritten.p95*1.2,results.serverSummary.handwritten.p95+1)
 check('server-comparative-budget',results.serverSummary.described.p95<=allowedServer,{allowedP95Ms:allowedServer,summary:results.serverSummary})

 const executablePath=process.env.PHASE0_CHROMIUM_EXECUTABLE
 const browser=await chromium.launch({headless:true,...(executablePath?{executablePath}:{})})
 results.environment.browserExecutable=executablePath??'Playwright-managed Chromium'
 results.environment.browserVersion=browser.version()
 try {
  for(let i=0;i<20;i++)for(const variant of i%2?['described','handwritten']:['handwritten','described']){
   const context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'})
   const page=await context.newPage();const js=new Map();const errors=[]
   page.on('response',r=>{if(new URL(r.url()).pathname.endsWith('.js'))js.set(new URL(r.url()).pathname,r)})
   page.on('pageerror',e=>errors.push(e.message))
   await openReady(page,`/bench/${variant}`,errors)
   const ready=await page.evaluate(()=>window.uiProofReady);results.browserSamples[variant].push(ready)
   if(i===0){
    const bytes=[...js].map(([url,response])=>{const file=path.resolve('dist',url.replace(/^\//,''));return {url,gzip:Number(response.headers()['content-length']),encoding:response.headers()['content-encoding'],normalizedArtifactGzip:gzipSync(fs.readFileSync(file)).length}})
    check(`${variant}-javascript-gzip-transport`,bytes.length>0&&bytes.every(b=>b.encoding==='gzip'&&b.gzip>0))
    results[`${variant}InitialJS`]={files:bytes,totalGzip:bytes.reduce((sum,x)=>sum+x.gzip,0)}
    const csp=await page.evaluate(()=>window.uiProofCSP)
    check(`${variant}-initial-csp-and-runtime`,csp.length===0&&errors.length===0,{csp,errors})
    check(`${variant}-bounded-virtual-dom`,await page.locator('[data-row-id]').count()<=20)
    for(let k=0;k<30;k++){
      const elapsed=await page.evaluate(async()=>{const input=document.querySelector('input[aria-label="Select record 1"]');const wanted=!input.checked;const start=performance.now();input.click();await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));const row=document.querySelector('[data-row-id="1"]');const count=document.querySelector('[data-testid="selection-count"]');if(input.checked!==wanted||row.dataset.selected!==String(wanted)||count.textContent!==`${wanted?1:0} selected on this page`)throw new Error('Selection did not update the controlled React UI');return performance.now()-start})
      results.interactionSamples[variant].push(elapsed)
    }
    const before=await page.locator('[data-row-id]').first().getAttribute('data-row-id')
    const nextResponse=page.waitForResponse(r=>r.url().includes('/bench/')&&r.request().headers()['x-inertia']==='true')
    await page.getByRole('button',{name:'Next page',exact:true}).click()
    const changed=await nextResponse;const changedJSON=await changed.json();await page.waitForFunction(()=>document.querySelector('[data-row-id]')?.getAttribute('data-row-id')==='51')
    check(`${variant}-inertia-partial-paging`,before==='1'&&JSON.stringify(Object.keys(changedJSON.props))==='["data"]')
    // This control is server-confirmed. Wait for its Inertia update before
    // asserting checked state; Playwright.uncheck requires an immediate toggle.
    await page.getByLabel('Show email column').click();await page.getByRole('columnheader',{name:'Email address'}).waitFor({state:'detached'})
    check(`${variant}-visible-projection-ui`,await page.getByLabel('Show email column').evaluate(el=>!el.checked))
    await page.getByLabel('Status',{exact:true}).selectOption('missing');await page.getByRole('heading',{name:'No records match'}).waitFor()
    await page.getByRole('button',{name:'Clear filters'}).click();await page.locator('[data-row-id="1"]').waitFor()
    if(variant==='described'){
      const revisitResponse=page.waitForResponse(r=>r.url().includes('/bench/')&&r.request().headers()['x-inertia']==='true')
      await page.evaluate(()=>window.uiProofRevisit());const revisited=await revisitResponse;const body=await revisited.json()
      await page.locator('[data-row-id="1"]').waitFor();check('browser-definition-cache-revisit',!('definition'in body.props)&&Boolean(revisited.request().headers()['x-gorazana-schema-etag']))
    }
    await page.setViewportSize({width:390,height:844});await page.screenshot({path:new URL(`${variant}-phone.png`,evidence).pathname,fullPage:true})
    check(`${variant}-phone-no-document-overflow`,await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
    await page.setViewportSize({width:1440,height:1000});await page.screenshot({path:new URL(`${variant}-desktop.png`,evidence).pathname,fullPage:true})
    const axe=await new AxeBuilder({page}).analyze();check(`${variant}-axe`,axe.violations.length===0,{violations:axe.violations.map(v=>({id:v.id,impact:v.impact}))})
    check(`${variant}-functional-runtime`,await page.evaluate(()=>window.uiProofErrors.length===0&&window.uiProofCSP.length===0))
   }
   await context.close()
  }
  results.browserSummary=Object.fromEntries(Object.entries(results.browserSamples).map(([k,v])=>[k,stats(v)]))
  results.interactionSummary=Object.fromEntries(Object.entries(results.interactionSamples).map(([k,v])=>[k,stats(v)]))
  const limit=results.browserSummary.handwritten.p95*1.2+50
  check('initial-js-180kb',results.describedInitialJS.totalGzip<=180000,{gzipBytes:results.describedInitialJS.totalGzip})
  check('operational-interactive-budget',results.browserSummary.described.p95<=limit&&results.browserSummary.described.p95<=1500&&results.browserSummary.handwritten.p95<=1500,{allowedDescribedP95Ms:limit,summary:results.browserSummary})
  check('local-feedback-100ms',Object.values(results.interactionSummary).every(v=>v.max<=100),{summary:results.interactionSummary})

  const tokens=JSON.parse(fs.readFileSync(new URL('../input/tokens.source.json',import.meta.url),'utf8'))
  const rgb=hex=>'rgb('+hex.slice(1).match(/../g).map(v=>parseInt(v,16)).join(', ')+')'
  for(const variant of ['cssmodules','tailwind','radix']){
    const context=await browser.newContext({viewport:{width:1280,height:900}});const page=await context.newPage();const errors=[]
    page.on('pageerror',e=>errors.push(e.message))
    await openReady(page,`/style/${variant}`,errors)
    const modes=[]
    for(const theme of ['light','dark'])for(const palette of ['studio','indigo']){
      await page.getByLabel('Appearance').selectOption(theme);await page.getByLabel('Palette').selectOption(palette)
      const expected=tokens.palettes[palette][theme]
      await page.waitForFunction(expected=>{const style=getComputedStyle(document.querySelector('[data-testid="primary"]'));return style.backgroundColor===expected.background&&style.color===expected.color},{background:rgb(expected.brand),color:rgb(expected['on-brand'])})
      const style=await page.getByTestId('primary').evaluate(el=>{const s=getComputedStyle(el);return {background:s.backgroundColor,color:s.color,borderRadius:s.borderRadius,fontFamily:s.fontFamily,height:s.height}})
      modes.push({theme,palette,...style,matches:style.background===rgb(expected.brand)&&style.color===rgb(expected['on-brand'])})
    }
    await page.getByLabel('Density').selectOption('comfortable')
    const height=await page.getByTestId('primary').evaluate(el=>el.getBoundingClientRect().height)
    await page.getByLabel('Amount',{exact:true}).fill('bad');await page.getByRole('alert').waitFor()
    const errorAssociated=await page.getByLabel('Amount',{exact:true}).getAttribute('aria-invalid')==='true'
    await page.getByLabel('Amount',{exact:true}).fill('140.00');await page.getByText('Send a receipt',{exact:true}).click()
    await page.getByTestId('primary').click();await page.getByRole('dialog').waitFor()
    const openInjectedStyles=await page.locator('style').count();const openInlineStyles=await page.locator('[style]').count()
    const dialogAxe=await new AxeBuilder({page}).analyze()
    await page.keyboard.press('Escape');await page.getByRole('dialog').waitFor({state:'hidden'})
    const focusRestored=await page.getByTestId('primary').evaluate(el=>el===document.activeElement)
    await page.emulateMedia({reducedMotion:'reduce'})
    const duration=await page.evaluate(()=>getComputedStyle(document.documentElement).getPropertyValue('--ui-duration-control').trim())
    const csp=await page.evaluate(()=>window.uiProofCSP)
    const injectedStyles=await page.locator('style').count();const inlineStyles=await page.locator('[style]').count()
    await page.setViewportSize({width:390,height:844});await page.screenshot({path:new URL(`styling-${variant}-phone.png`,evidence).pathname,fullPage:true})
    const overflow=await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth)
    await page.setViewportSize({width:1280,height:900});await page.screenshot({path:new URL(`styling-${variant}-dark.png`,evidence).pathname,fullPage:true})
    results.styling[variant]={modes,comfortableHeight:height,errorAssociated,focusRestored,reducedMotionDuration:duration,csp,injectedStyles,inlineStyles,openInjectedStyles,openInlineStyles,errors,phoneOverflow:overflow,dialogAxeViolations:dialogAxe.violations.map(v=>({id:v.id,impact:v.impact}))}
    if(variant!=='radix'){
      check(`${variant}-token-bridge`,modes.every(x=>x.matches)&&height>=44&&duration==='0ms')
      check(`${variant}-strict-csp`,csp.length===0&&injectedStyles===0&&inlineStyles===0&&openInjectedStyles===0&&openInlineStyles===0&&errors.length===0,{csp,injectedStyles,inlineStyles,openInjectedStyles,openInlineStyles,errors})
      check(`${variant}-field-modal-accessibility`,errorAssociated&&focusRestored&&!overflow&&dialogAxe.violations.length===0,{focusRestored,overflow,violations:dialogAxe.violations.map(v=>v.id)})
    }
    await context.close()
  }
  const probeContext=await browser.newContext();const probe=await probeContext.newPage();const response=await probe.goto(`${base}/style/cssmodules`);await probe.waitForFunction(()=>window.uiProofReady!==undefined)
  const policy=response.headers()['content-security-policy']
  await probe.evaluate(()=>{const style=document.createElement('style');style.textContent='body{color:rgb(1,2,3)}';document.head.append(style);const script=document.createElement('script');script.textContent='window.uiUntrustedScriptRan=true';document.head.append(script)})
  await probe.waitForFunction(()=>window.uiProofCSP.length>=2)
  const probeResult=await probe.evaluate(()=>({violations:window.uiProofCSP,scriptRan:Boolean(window.uiUntrustedScriptRan),color:getComputedStyle(document.body).color}))
  check('csp-policy-enforced-negative-probe',!policy.includes('unsafe-inline')&&!policy.includes('unsafe-eval')&&!probeResult.scriptRan&&probeResult.color!=='rgb(1, 2, 3)',probeResult)
  await probeContext.close()
 } finally {await browser.close()}
 results.completedAt=new Date().toISOString();results.finalLoad=os.loadavg();results.pass=results.gates.every(g=>g.pass)
} catch(error){results.fatal=String(error.stack??error);results.pass=false;console.error(error)}
fs.writeFileSync(new URL('results.json',evidence),JSON.stringify(results,null,2)+'\n')
console.log(JSON.stringify({pass:results.pass,gates:results.gates.length,failures:results.gates.filter(g=>!g.pass),fatal:results.fatal,server:results.serverSummary,browser:results.browserSummary,interaction:results.interactionSummary,initialJS:results.describedInitialJS?.totalGzip,radix:results.styling.radix},null,2))
if(!results.pass)process.exitCode=1
