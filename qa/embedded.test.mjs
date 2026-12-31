// Exercises the built binary in an isolated, empty data directory, with no external calls.
import test from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { createInterface } from 'node:readline'

test('embedded assets, SSE and writes against isolated legacy-shaped files', {timeout:30000}, async t=>{
  const child=spawn(process.execPath,[fileURLToPath(new URL('./preview.mjs',import.meta.url)),'--empty'],{
    windowsHide:true,stdio:['ignore','pipe','ignore'],
  })
  let base
  t.after(async ()=>{
    if (child.exitCode !== null) return
    if(base) await fetch(base+'/internal/shutdown',{method:'POST',signal:AbortSignal.timeout(2000)}).catch(()=>{})
    if(child.exitCode===null) await once(child,'exit',{signal:AbortSignal.timeout(5000)})
  })
  const output=createInterface({input:child.stdout})
  for await(const line of output){
    const match=/^Mock preview ready (http:\/\/127\.0\.0\.1:\d+)$/.exec(line)
    if(match){base=match[1];break}
  }
  assert.ok(base,'isolated preview failed to start')
  async function request(path,method='GET',payload){
    const res=await fetch(base+path,{method,signal:AbortSignal.timeout(5000),headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)})
    assert.equal(res.status,200,method+' '+path)
    return res.json()
  }
  // A stale executable may serve a complete but outdated set of assets.
  async function checkAsset(route,name){
    assert.match(name,/^[\w.-]+\.(?:html|js|css|svg)$/)
    const expected=await readFile(new URL('../static/'+name,import.meta.url))
    const res=await fetch(base+route,{redirect:'error',signal:AbortSignal.timeout(5000)})
    assert.equal(res.status,200,name)
    assert.ok(expected.length>0 && expected.equals(Buffer.from(await res.arrayBuffer())),name+' differs from the build inputs')
    return expected
  }
  const html=(await checkAsset('/','index.html')).toString('utf8')
  const assets=new Set(Array.from(html.matchAll(/(?:src|href)="(\/static\/[^"]+)"/g),match=>match[1]))
  assert.ok(assets.size>=4)
  for(const path of assets) await checkAsset(path,new URL(path,base).pathname.slice('/static/'.length))
  const initial=await request('/api/dashboard')
  assert.ok(initial.items.length===0 && initial.claims.length===0 && initial.recurring.length===0)
  const events=await fetch(base+'/api/events',{signal:AbortSignal.timeout(15000)})
  const stream=events.body.pipeThrough(new TextDecoderStream()).getReader()
  let buffer=''
  async function expectEvent(name){
    while(!buffer.includes('event: '+name+'\n')){
      const {done,value}=await stream.read()
      if(done)assert.fail('event stream closed')
      buffer+=value
    }
    buffer=buffer.slice(buffer.indexOf('event: '+name+'\n')+name.length+8)
  }
  try{
    await expectEvent('scan')
    const payload={source:'manual',text:'上海招行信用卡满100元减20元，明天截止',split_messages:false}
    const first=await request('/api/ingest','POST',payload)
    assert.equal(first.added_count,1)
    await expectEvent('changed')
    const item=first.items[0]
    assert.equal(item.estimated_amount,20)
    assert.ok(item.expires_at)
    assert.equal((await request('/api/ingest','POST',payload)).added_count,0)
    const route='/api/items/'+encodeURIComponent(item.id)
    await request(route+'/read','PUT',{read:true})
    const {benefit}=await request(route+'/promote','POST',{cycle:'weekly',reminder_weekday:'MO',refresh_day:'每周一'})
    const toggle='/api/recurring/'+benefit.id+'/toggle-claim'
    assert.equal((await request(toggle,'POST')).claimed,true)
    const {claim}=await request('/api/claims','POST',{title:'模拟立减',source_item_id:item.id,face_value_yuan:20,cost_yuan:1,status:'pending'})
    await request('/api/claims/'+claim.id+'/settle','POST',{actual_income_yuan:18})
    const saved=await request('/api/dashboard')
    assert.equal(saved.items.length,1)
    assert.ok(saved.items[0].read && saved.items[0].promoted_to_recurring)
    assert.ok(saved.recurring[0].claimed_periods.includes(saved.periods.weekly))
    assert.equal(saved.claims_summary.month_realized_yuan,17)
    assert.equal(saved.claims_summary.month_pending_face_yuan,0)
    assert.equal(saved.claims[0].source_item_id,item.id)
    assert.equal((await request(toggle,'POST')).claimed,false)
    const benefitRoute='/api/recurring/'+benefit.id
    await request(benefitRoute,'PUT',{title:'模拟月末打卡',cycle:'monthly',reminder_day_of_month:31})
    const calendar=await fetch(base+'/api/recurring/export.ics',{signal:AbortSignal.timeout(5000)})
    assert.equal(calendar.status,200)
    assert.match(await calendar.text(),/RRULE:FREQ=MONTHLY;BYMONTHDAY=31\r\n/)
    const translated=await fetch(base+'/api/recurring/export.ics?lang=en',{signal:AbortSignal.timeout(5000)})
    const calendarText=await translated.text()
    assert.match(calendarText,/SUMMARY:Claim 模拟月末打卡/)
    assert.match(calendarText,/RRULE:FREQ=MONTHLY;BYMONTHDAY=31\r\n/)
    await request(benefitRoute,'DELETE')
    const afterDelete=await request('/api/dashboard')
    assert.equal(afterDelete.recurring.length,0)
    assert.equal(afterDelete.items[0].promoted_to_recurring,false)
    assert.equal(afterDelete.claims[0].source_item_id,item.id)
    assert.equal((await request(route+'/enrich','POST')).enriched,false)
    assert.equal((await request(route+'/promote','POST',{cycle:'daily',refresh_day:'每日'})).benefit.source_item_id,item.id)
    await request('/api/profile','PUT',{notify:{language:'en'}})
    const afterLanguage=await request('/api/dashboard')
    assert.equal(afterLanguage.profile.notify.language,'en')
    assert.equal(afterLanguage.claims_summary.month_realized_yuan,17)
    assert.ok(afterLanguage.items[0].read && afterLanguage.items[0].promoted_to_recurring)
    const second=await request('/api/ingest','POST',{text:'上海招行满100元送5元券，截止 18:00',source:'manual'})
    assert.equal(second.items[0].estimated_amount,5)
    assert.ok(second.items[0].expires_at)
  }finally{await stream.cancel()}
})
