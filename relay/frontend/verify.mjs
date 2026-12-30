import {readdirSync} from 'node:fs'
import {spawnSync} from 'node:child_process'
import {fileURLToPath} from 'node:url'
const root = new URL('../../static/',import.meta.url)
const files=readdirSync(root).filter(f=>/\.m?js$/.test(f))
if(!files.length) throw Error('没有前端脚本')
for(const file of files) {
  const result=spawnSync(process.execPath,['--check',fileURLToPath(new URL(file,root))],{stdio:'pipe'})
  if(result.status!==0)throw Error(file+' 语法检查失败')
}
console.log('语法检查通过',files.length)
