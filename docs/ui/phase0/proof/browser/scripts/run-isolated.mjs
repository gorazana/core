// Keep server and client in one process/network namespace. Synthetic proof only.
import fs from 'node:fs'
import path from 'node:path'
import {pathToFileURL, fileURLToPath} from 'node:url'
import {spawn} from 'node:child_process'
import {randomUUID} from 'node:crypto'
import {chromium} from '@playwright/test'

const browserRoot=fileURLToPath(new URL('../',import.meta.url))
const proofRoot=fileURLToPath(new URL('../../',import.meta.url))
const evidence=fileURLToPath(new URL('../../../evidence/',import.meta.url))
const addr=process.env.PHASE0_PROOF_ADDR??'127.0.0.1:4389'
if(!/^127\.0\.0\.1:\d+$/.test(addr))throw new Error('Use a loopback IPv4 address for this proof')
const base=`http://${addr}`
let executablePath=process.env.PHASE0_CHROMIUM_EXECUTABLE
if(process.env.PHASE0_BROWSER_MODULE){
 const distribution=(await import(pathToFileURL(path.resolve(process.env.PHASE0_BROWSER_MODULE)).href)).default
 executablePath=await distribution.executablePath()
 // Only use the executable. Do not copy a distributor's web-security flags.
}
const runID=randomUUID()
const server=spawn('./phase0-server',['-addr',addr],{cwd:path.join(proofRoot,'server'),env:{...process.env,GOMAXPROCS:'2',PHASE0_RUN_ID:runID},stdio:['ignore','inherit','inherit']})
let spawnError
let verificationChild
let interrupted=false
const stopOwned=signal=>{
 interrupted=true;verificationChild?.kill(signal);server.kill(signal)
 const timeout=setTimeout(()=>{verificationChild?.kill('SIGKILL');server.kill('SIGKILL')},5000)
 timeout.unref()
}
const onInterrupt=()=>stopOwned('SIGINT'),onTerminate=()=>stopOwned('SIGTERM')
process.once('SIGINT',onInterrupt);process.once('SIGTERM',onTerminate)
server.once('error',error=>{spawnError=error})
try{
 const deadline=Date.now()+Number(process.env.PHASE0_STARTUP_TIMEOUT_MS??120000)
 let ready=false
 while(Date.now()<deadline){
  if(spawnError)throw spawnError
  if(interrupted)throw new Error('Proof runner interrupted')
  if(server.exitCode!==null)throw new Error(`Proof server exited ${server.exitCode}`)
  try{const response=await fetch(`${base}/fixture`);if(response.ok&&(await response.json()).runID===runID){ready=true;break}}catch{}
  await new Promise(resolve=>setTimeout(resolve,250))
 }
 if(!ready)throw new Error('Proof server did not become ready before the startup deadline')
 if(process.argv.includes('--smoke')){
  const browser=await chromium.launch({headless:true,...(executablePath?{executablePath}:{})})
  try{
   const page=await browser.newPage();const errors=[]
   page.on('pageerror',error=>errors.push(error.message))
   await page.goto(`${base}/bench/described`)
   await page.waitForFunction(()=>window.uiProofReady!==undefined)
   const state=await page.evaluate(()=>({ready:window.uiProofReady,errors:window.uiProofErrors,csp:window.uiProofCSP,rows:document.querySelectorAll('[data-row-id]').length,initialDataScripts:document.querySelectorAll('script[data-page="app"][type="application/json"]').length}))
   const report={browser:browser.version(),errors,state,pass:errors.length===0&&state.errors.length===0&&state.csp.length===0&&state.rows===20&&state.initialDataScripts===1}
   fs.mkdirSync(evidence,{recursive:true});fs.writeFileSync(path.join(evidence,'launcher-smoke.json'),JSON.stringify(report,null,2)+'\n')
   console.log(JSON.stringify(report,null,2));if(!report.pass)process.exitCode=1
  }finally{await browser.close()}
 }else{
  verificationChild=spawn(process.execPath,['scripts/verify.mjs'],{cwd:browserRoot,env:{...process.env,PHASE0_BASE_URL:base,...(executablePath?{PHASE0_CHROMIUM_EXECUTABLE:executablePath}:{})},stdio:'inherit'})
  const code=await new Promise((resolve,reject)=>{
   const serverExited=()=>{verificationChild.kill('SIGTERM');reject(new Error('Owned proof server exited during verification'))}
   server.once('exit',serverExited)
   verificationChild.once('error',error=>{server.off('exit',serverExited);reject(error)})
   verificationChild.once('exit',code=>{server.off('exit',serverExited);resolve(code)})
  })
  process.exitCode=code??1
 }
}finally{
 if(server.exitCode===null&&server.signalCode===null&&!spawnError){await new Promise(resolve=>{server.once('exit',resolve);server.kill('SIGTERM')})}
 process.off('SIGINT',onInterrupt);process.off('SIGTERM',onTerminate)
}
