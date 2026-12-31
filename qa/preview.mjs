// Standalone mock server for testing the embedded UI. Never opens the project's data directory.
import { mkdtemp, mkdir, writeFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawn } from 'node:child_process'
import { createServer } from 'node:http'
import { once } from 'node:events'
import { setTimeout as delay } from 'node:timers/promises'

const directory = await mkdtemp(join(tmpdir(), 'promo-radar-preview-'))
const data = join(directory, 'data')
await mkdir(data)
const save = (name, value) => writeFile(join(data, name + '.json'), JSON.stringify(value), { flag: 'wx' })
const local = new Date()
const day = (days = 0) => {
  const d = new Date(local)
  d.setDate(d.getDate() + days)
  return [d.getFullYear(), String(d.getMonth()+1).padStart(2,'0'), String(d.getDate()).padStart(2,'0')].join('-')
}
const coupon = `<svg xmlns="http://www.w3.org/2000/svg" width="440" height="300" viewBox="0 0 440 300">
<rect width="440" height="300" fill="#043e47"/><path fill="#0f716e" d="M160 300L440 50V300Z"/>
<rect x="38" y="40" width="364" height="220" rx="20" fill="#d9fff1"/>
<g fill="#07514c" font-family="sans-serif" text-anchor="middle">
<text x="220" y="99" font-size="25">周末消费券</text><text x="220" y="188" font-weight="bold" font-size="82">¥20</text>
<text x="220" y="230" font-size="18">满 100 元可用 · 示例</text></g></svg>`
async function listen(s) {
  s.listen(0,'127.0.0.1')
  await once(s,'listening')
  return '127.0.0.1:'+s.address().port
}
const media = createServer((req,res) => {
  res.writeHead(200,{'Content-Type':'image/svg+xml'})
  res.end(coupon)
})
const photo = 'http://' + await listen(media) + '/sample.svg'
const reservation = createServer()
const addr = await listen(reservation)
const origin = 'http://' + addr
const banks = ['招商银行','工商银行','建设银行','农业银行']
const tiers = ['信用卡','二类','一类','二类']
const regions = ['上海','深圳','北京','北京']
const cards = banks.map((bank, i) => ({
  id:'sample-'+i, bank, tier:tiers[i], region:regions[i], province:i===1?'广东':regions[i],
}))
await save('profile', { device:'iPhone',cards,scan_interval_minutes:0,platforms:['微信立减金','支付宝'],living_regions:['北京','上海'],
  notify:{enabled:false,desktop_toast:false},llm:{enabled:false},wealth_sync:{enabled:false,auto_sync:false} })
const items = [
 ['周末餐饮满 100 减 20，掌上生活领券',20,0,'掌上生活 → 饭票 → 周末餐饮 → 立即领取'],
 ['工行微信支付立减金，满 30 元可用',8.8,1,'工银 e 生活 → 精选 → 微信支付'],
 ['建行生活加油券，每周五开放领取',15,2,'建行生活 → 汽车服务 → 领券中心'],
 ['农行掌银签到领话费，限北京地区',5,3,'掌上银行 → 我的 → 签到有礼'],
 ['微信支付摇一摇，无门槛立减',2,-1,'微信 → 服务 → 收付款'],
 ['支付宝出行，公交地铁随机减',1.5,-1,'支付宝 → 出行 → 优惠'],
 ['北京银行消费季新客专享',18,-1,'首页 → 消费季'],
 ['安卓设备专属抽奖',3,-1,'应用商店 → 活动中心'],
 ['长标题示例 · 跨行支付活动仅限指定地区，完成任意一笔符合要求的线下支付后可在次日返回活动中心查看领取结果',null,0,'首页 → 商户专区 → '+ '长路径'.repeat(25)],
].map(([title,amount,n,path],i) => ({
 id:'demo-'+i, title, suggested_path:path, estimated_amount:amount, source:'manual', source_label:i%2?'清风 · 示例':'卡农 · 示例',
 category:['bank','bank','bank','bank','vx','cash_alipay','unheld_bank','filtered','bank'][i],
 verdict:({2:'maybe',6:'unheld',7:'filtered'})[i] || 'matched', score:i===0?5:3,
 detected_banks:n>=0?[banks[n]]:i===6?['北京银行']:[], detected_regions:n>=0?[regions[n]]:[],
 matched_cards:n>=0?[banks[n]+'('+regions[n]+'·'+tiers[n]+')']:[],
 reasons:[i===6?'未持有该银行的卡':i===7?'设备不符，活动仅限安卓':n>=0?'银行、地区和卡种均匹配':'常用平台匹配'],
 body:'每位用户限领一次，名额有限。请在活动页核对适用门店和使用条件。',warnings:i===2?['请核实是否仅限新客户']:[],
 images:i===0?[photo]:[], read:i===3, expires_at:i===0?day(1)+'T23:59:59Z':i===3?day(-2)+'T12:00:00Z':'',
 fetched_at:day()+' '+(18-i)+':05:00', published_at:day()+' '+(18-i)+':00:00',
}))
const blank=process.argv.includes('--empty')
await save('items',blank?[]:items)
await save('recurring',blank?[]:['周末餐饮消费券','微信支付立减金','加油满减券','掌银每日签到'].map((title,i)=>({
 id:'benefit-'+i, title, bank_or_platform:banks[i], region:regions[i], cycle:['weekly','monthly','monthly','daily'][i],
 estimated_value:items[i].estimated_amount, claim_path:items[i].suggested_path, claimed_periods:i===2?[day().slice(0,7)]:[],
 refresh_day:['每周五','每月 1 日','每月 8 日','每日'][i],
})))
await save('claims',blank?[]:[36,8.8,12,5,15,20,10,12,15,28].map((v,i)=>({
 id:'record-'+i,title:['周末餐饮立减','微信支付优惠','生活缴费券','掌银签到'][i%4],bank_or_platform:banks[i%4],
 record_date:day(i<4?0:-i),status:i===3?'pending':'sold',cost_yuan:0,face_value_yuan:v,actual_income_yuan:i===3?0:v,source_item_id:i===3?'demo-3':'',
})))
await new Promise(resolve=>reservation.close(resolve))
const binary = process.env.PROMO_RADAR_BIN || fileURLToPath(new URL('../promo-radar.exe',import.meta.url))
const server = spawn(binary,['--dir',directory,'--addr',addr,'--lan-readonly'],{cwd:directory,windowsHide:true,stdio:'ignore'})
// Only remove this invocation's newly created fixture after the executable releases it.
const closed=new Promise(resolve=>server.once('close',resolve))
let startFailed=false
server.once('error',()=>{startFailed=true})
const stop = () => { if(server.exitCode===null) server.kill() }
process.on('SIGINT',stop)
process.on('SIGTERM',stop)
try {
  let ready=false
  for(let i=0;i<60 && !startFailed && server.exitCode===null;i++){
    await delay(100)
    try {
      const response=await fetch(origin+'/api/dashboard',{signal:AbortSignal.timeout(2000)})
      if(response.ok && (await response.json()).profile.cards[0]?.id==='sample-0'){ready=true;break}
    }catch{}
  }
  if(!ready)throw Error('模拟服务未能就绪')
  console.log('Mock preview ready',origin)
  console.log('Close with Ctrl+C or POST /internal/shutdown on this preview only.')
  const limit=setTimeout(stop,30*60*1000)
  try { await closed } finally { clearTimeout(limit) }
}finally{
  stop()
  await closed
  media.close()
  media.closeAllConnections()
  await rm(directory,{recursive:true,force:true,maxRetries:4})
}
