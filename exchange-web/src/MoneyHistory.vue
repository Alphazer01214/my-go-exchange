<script setup lang="ts">
import {ref,watch,onUnmounted} from 'vue'
import {useRoute,useRouter} from 'vue-router'
import {RefreshCw} from '@lucide/vue'
import {account,changed,kinds,money,revision,states,type Kind} from './funds'
import {api,date,notify} from './api'
import {PAGE_SIZE,POLL_MS} from './constant/api'
import {TRANSACTION_NAMES} from './constant/display'
const props=defineProps<{kind?:Kind|'simulation';assets:string[]}>()
const tabs={deposits:'充值记录',withdrawals:'提现记录',transfers:'划转记录',transactions:'资产流水'}
type Tab=keyof typeof tabs
const route=useRoute(),router=useRouter()
const tab=ref<Tab>(props.kind?'transactions':Object.hasOwn(tabs,String(route.query.tab))?route.query.tab as Tab:'deposits')
const kind=ref<Kind|'simulation'>(props.kind||'funding')
interface Entry{id:number;asset:string;amount:string;created_at:number;status:string;reason?:string;address?:string;from_type:Kind;to_type:Kind;balance:string;message:string;tx_type:string;fee:string;reviewed_at?:number}
const rows=ref<Entry[]>([]),asset=ref(''),page=ref(1),total=ref(0),busy=ref(false),error=ref(''),cancelling=ref(false)
let seq=0
async function load(){
 const n=++seq
 busy.value=true
 try{
 const sim=tab.value==='transactions'&&kind.value==='simulation'
 const q=new URLSearchParams({page:String(page.value),size:String(PAGE_SIZE),asset:asset.value,is_sim:String(sim)})
 if(tab.value==='transactions')q.set('type',sim?'spot':kind.value)
 const data=await api<Record<Tab,Entry[]>&{total:number}>('accounts/'+tab.value+'?'+q)
 if(n!==seq)return
 rows.value=data[tab.value]??[];total.value=data.total;error.value=''
 }catch(e){if(n===seq)error.value=(e as Error).message}
 finally{if(n===seq)busy.value=false}
}
function choose(k:Tab){tab.value=k;void router.replace({query:{tab:k}})}
watch(()=>route.query.tab,v=>{if(!props.kind)tab.value=Object.hasOwn(tabs,String(v))?v as Tab:'deposits'})
watch([tab,kind,asset],()=>{page.value=1;rows.value=[];total.value=0;void load()})
watch([page,revision],load,{immediate:true})
const timer=setInterval(()=>{if(!document.hidden&&!busy.value)void load()},POLL_MS.assets)
onUnmounted(()=>{seq++;clearInterval(timer)})
async function cancel(r:Entry){
 if(cancelling.value||!confirm('撤回 #'+r.id+' 的提现申请并解冻 '+money(r.amount)+' '+r.asset+'？'))return
 cancelling.value=true
 try{await account('/withdraw/'+r.id+'/cancel',{});changed('提现申请已撤回，资金已解冻')}
 catch(e){notify((e as Error).message);void load()}finally{cancelling.value=false}
}
</script>
<template>
<section class="history">
<div class="tools"><h2 v-if="props.kind">资产流水</h2>
<div v-else class="tabs"><button v-for="(name,k) in tabs" :key="k" :class="{active:k===tab}" @click="choose(k)">{{name}}</button></div>
<select aria-label="流水账户" v-if="!props.kind&&tab==='transactions'" v-model="kind"><option v-for="(label,k) in kinds" :key="k" :value="k">{{label}}</option><option value="simulation">模拟现货</option></select>
<select aria-label="筛选资产" v-model="asset"><option value="">全部币种</option><option v-for="symbol in assets" :key="symbol">{{symbol}}</option></select>
<button aria-label="刷新记录" :disabled="busy" @click="load"><RefreshCw :size="15"/></button></div>
<div class="scroll"><table>
<thead><tr><th>时间 / 编号</th><th>币种</th><th v-if="tab==='transactions'">类型</th><th v-if="tab==='transfers'">划转方向</th><th>金额</th>
<template v-if="tab==='transactions'"><th>手续费</th><th>余额</th><th>备注</th></template>
<template v-else><th v-if="tab==='withdrawals'">收款信息</th><th>状态</th><th v-if="tab!=='transfers'">处理时间 / 备注</th><th v-if="tab==='withdrawals'">操作</th></template></tr></thead>
<tbody><tr v-for="r in rows" :key="r.id"><td>{{date(r.created_at)}}<br/><small>#{{r.id}}</small></td><td>{{r.asset}}</td>
<td v-if="tab==='transactions'">{{TRANSACTION_NAMES[r.tx_type]||r.tx_type}}</td>
<td v-if="tab==='transfers'">{{kinds[r.from_type]}} → {{kinds[r.to_type]}}</td>
<td :class="{red:+r.amount<0}">{{money(r.amount)}}</td>
<template v-if="tab==='transactions'"><td>{{money(r.fee)}}</td><td>{{money(r.balance)}}</td><td>{{r.message||'—'}}</td></template>
<template v-else><td v-if="tab==='withdrawals'" class="long">{{r.address}}</td><td :class="{green:r.status==='completed',amber:r.status==='pending',red:r.status==='rejected'}">{{states[r.status]||r.status}}</td><td v-if="tab!=='transfers'" class="long">{{r.reviewed_at?date(r.reviewed_at):'—'}}<p v-if="r.reason">{{r.reason}}</p></td>
<td v-if="tab==='withdrawals'"><button v-if="r.status==='pending'" class="green" :disabled="cancelling" @click="cancel(r)">撤回</button></td></template>
</tr></tbody></table></div>
<div class="empty red" v-if="error">{{error}}</div><div v-else-if="!rows.length" class="empty">{{busy?'加载中…':'暂无'+tabs[tab]}}</div>
<div v-if="total>PAGE_SIZE" class="pager"><button :disabled="busy||page===1" @click="page--">上一页</button>{{page}} / {{Math.ceil(total/PAGE_SIZE)}}<button :disabled="busy||page*PAGE_SIZE>=total" @click="page++">下一页</button></div>
</section>
</template>
<style scoped>
.tools{display:flex;align-items:center;flex-wrap:wrap;padding:12px 18px;gap:10px}.tools>:first-child{margin-right:auto}.tabs{border:0;padding:0;max-width:100%}.long{white-space:normal;overflow-wrap:anywhere;min-width:150px;max-width:290px}.long p{margin:0;color:var(--muted)}
</style>
