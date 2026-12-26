const assert = require('node:assert/strict'), fs = require('node:fs'), path = require('node:path'), Module = require('node:module')
const base = path.resolve(process.argv[2]), root = process.cwd()
let command, focused, saved, interval
const bar = {show(){}, dispose(){}}
const vscode = {
  workspace: {isTrusted:true,workspaceFolders:[{uri:{scheme:'file',fsPath:root}}]},
  window: {state:{focused:true},createStatusBarItem:()=>bar,showQuickPick:async list=>{
    assert.deepEqual(list.map(x=>x.id),['active'])
    return list[0]
  },onDidChangeWindowState:fn=>{focused=fn;return {dispose(){}}},showWarningMessage:msg=>{throw Error(msg)}},
  StatusBarAlignment:{Left:1},commands:{registerCommand:(_,fn)=>{command=fn;return {dispose(){}}}}
}
const load=Module._load
Module._load=function(id,...args){return id==='vscode'?vscode:load.call(this,id,...args)}
global.setInterval=(fn,ms)=>{interval=ms;return 1}
const context={subscriptions:[],workspaceState:{get:(k,d)=>saved??d,update:async(k,v)=>{saved=v}},asAbsolutePath:f=>path.join(base,f),extensionPath:base}
const delay=ms=>new Promise(r=>setTimeout(r,ms))
async function until(re){for(let n=0;n<60;n++){if(re.test(bar.text))return;await delay(50)}throw Error(String(bar.text)+' '+bar.tooltip)}
;(async()=>{
const ext=require(path.join(base,'extension.js'))
await ext.activate(context)
await until(/选择任务/)
assert.match(bar.text,/周待更新/)
assert.doesNotMatch(bar.text,/团队周/)
const logs=path.join(process.env.CODEX_HOME,'sessions/2025/01/01')
fs.mkdirSync(logs,{recursive:true})
const sample=(timestamp,plan_type,used_percent)=>JSON.stringify({type:'event_msg',timestamp,payload:{
  type:'token_count',rate_limits:{limit_id:'codex',plan_type,secondary:{
    window_minutes:10080,used_percent,resets_at:Math.floor(Date.now()/1000)+318600}}}})
fs.writeFileSync(path.join(logs,'rollout-test.jsonl'),[
  sample('1','self_serve_business_prolite',32),sample('2','prolite',45)
].join('\n'))
assert.equal(interval,30000)
await command()
assert.equal(saved,'active')
await until(/新文件1/)
assert.match(bar.text,/周 32% \(3d 16h\)/)
assert.doesNotMatch(bar.text,/团队周|个人周|45%|◀/)
console.log(bar.text)
fs.writeFileSync('repo/two','2')
focused({focused:true})
await until(/新文件2/)
context.subscriptions.splice(0).forEach(s=>s.dispose())
await ext.activate(context)
await until(/新文件2/)
console.log('selection, refresh and restored state OK')
})().catch(e=>{console.error(e);process.exitCode=1})
