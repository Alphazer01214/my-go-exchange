<script setup lang="ts">
import {computed,ref,watch,onUnmounted} from 'vue'
import {useRoute,useRouter} from 'vue-router'
import {ArrowDownLeft,ArrowUpRight,ArrowLeftRight,Wallet,Layers,ChartCandlestick,RefreshCw,ChevronRight,LockKeyhole} from '@lucide/vue'
import {AUTH,POLL_MS} from './constant/api'
import {session,auth,readPublic,notify} from './api'
import {D,balances,initFunds,type Balance} from './orders'
import {account,begin,changed,fundsError,kinds,money,refreshStatus,revision,status,type Kind,type Overview,type Row,type Action} from './funds'
import {instruments,symbol} from './catalog'
import MoneyHistory from './MoneyHistory.vue'
const route=useRoute(),router=useRouter()
const views={overview:'资产总览',...kinds,simulation:'模拟现货',history:'资金记录'}
type View=keyof typeof views
const view=computed(()=> (route.params.view||'overview') as View)
const icons={funding:Wallet,spot:ChartCandlestick,contract:Layers}
const colors={funding:'#26daa6',spot:'#719bff',contract:'#c798ff'}
const data=ref<Overview>(),sim=ref<Balance[]>([]),prices=ref<Record<string,string>>({USDT:'1'})
const busy=ref(false),error=ref(''),hide=ref(false),search=ref(''),claiming=ref(false)
const kind=computed(()=>Object.hasOwn(kinds,view.value)?view.value as Kind:undefined)
const opened=computed(()=>status.value?.spot_opened&&status.value?.funding_opened)
const net=computed(()=>Object.entries(data.value?.net_by_asset??{}))
const rows=computed(()=>{
 if(view.value==='simulation')return sim.value.map(a=>({...a,type:'spot',enable:true})) as Row[]
 return (data.value?.accounts??[]).filter(a=>!kind.value||a.type===kind.value)
})
const visible=computed(()=>rows.value.filter(a=>(!hide.value||+a.balance||+a.deficit)&&a.asset.includes(search.value.trim().toUpperCase())))
const assets=computed(()=>Array.from(new Set([...net.value.map(([asset])=>asset),...sim.value.map(a=>a.asset)])))
function estimate(a:Row){
 const rate=prices.value[a.asset]
 return rate?new D(a.balance).minus(a.deficit).times(rate):undefined
}
function subtotal(list:Row[]){return list.reduce((v,a)=>v.plus(estimate(a)??0),new D(0))}
const distribution=computed(()=>Object.keys(kinds).map(k=>{const type=k as Kind;return {type,value:subtotal(rows.value.filter(a=>a.type===type))}}))
const value=computed(()=>subtotal(rows.value))
const missing=computed(()=>[...new Set(rows.value.filter(a=>+a.balance&&!prices.value[a.asset]).map(a=>a.asset))])
const ring=computed(()=>{
 const total=distribution.value.reduce((v,d)=>v+Math.max(0,d.value.toNumber()),0)
 let at=0
 return total?'conic-gradient('+distribution.value.map(d=>{const start=at;at+=Math.max(0,d.value.toNumber())*100/total;return colors[d.type]+' '+start+'% '+at+'%'}).join(',')+')':'var(--line)'
})
function trade(type:Kind,asset:string){
 const market=instruments.value.find(m=>m.is_sim===(view.value==='simulation')&&m.type===(type==='contract'?'perpetual':'spot')&&(m.base_asset===asset||m.quote_asset===asset))
 if(!market){notify('暂无对应交易品种');return}
 symbol.value=market.symbol;void router.push('/')
}
let seq=0
async function load(){
 if(!session.value)return
 const n=++seq
 busy.value=true
 try{
 await refreshStatus()
 const res=await account<Overview>('/overview')
 const simulation=view.value==='simulation'?await balances(true):[]
 if(n!==seq)return
 data.value=res;sim.value=simulation;error.value=''
 const rates:Record<string,string>={USDT:'1'}
 const tickers=instruments.value.filter(m=>m.type==='spot'&&m.quote_asset==='USDT'&&+res.net_by_asset[m.base_asset]!)
 await Promise.allSettled(tickers.map(async m=>{
 const t=await readPublic<{empty?:boolean;close:number;update_at:number}>('market/ticker?symbol='+encodeURIComponent(m.symbol))
 if(!t.empty&&t.close>0&&Date.now()-t.update_at<60000)rates[m.base_asset]=String(t.close)
 }))
 if(n===seq)prices.value=rates
 }catch(e){if(n===seq)error.value=(e as Error).message}
 finally{if(n===seq)busy.value=false}
}
watch([view,revision],()=>{search.value='';void load()},{immediate:true})
watch(()=>route.query.action,v=>{
 if(session.value&&typeof v==='string'&&['deposit','withdraw','transfer','open','contract'].includes(v)){
 begin(v as Action);void router.replace({path:route.path})
 }
},{immediate:true})
const timer=setInterval(()=>{if(!document.hidden&&!busy.value)void load()},POLL_MS.assets)
onUnmounted(()=>{seq++;clearInterval(timer)})
async function claim(){
 claiming.value=true
 try{await initFunds();changed('模拟初始资金只发放一次，已有余额不会重置')}catch(e){notify((e as Error).message)}finally{claiming.value=false}
}
</script>
<template>
<div class="page wallet">
<div class="row title"><h1>我的资产</h1><small v-if="session">{{session.member.username}} · UID {{session.member.id}}</small><button aria-label="刷新资产" :disabled="busy" @click="load"><RefreshCw :size="16"/></button></div>
<div class="asset-nav"><RouterLink v-for="(title,v) in views" :key="v" :class="{on:view===v}" :to="v==='overview'?'/assets':'/assets/'+v">{{title}}</RouterLink></div>
<section v-if="!session" class="empty"><button class="primary" @click="auth=AUTH.login">登录查看资产</button></section>
<template v-else>
<p class="red" role="alert" v-if="error||fundsError">{{error||fundsError}}</p>
<MoneyHistory v-if="view==='history'" :assets="assets"/>
<template v-else-if="view==='simulation'">
<div class="row"><p>模拟资金独立记账，不可划转或提现。</p><button class="primary" :disabled="claiming" @click="claim">领取初始资金（仅一次）</button></div>
</template>
<template v-else-if="status&&data">
<section v-if="!opened||view==='contract'&&!status.contract_opened" class="onboard">
<LockKeyhole class="green" :size="30"/><h2>{{opened?'开通永续合约':'开通交易账户'}}</h2>
<p>{{opened?'使用 USDT 作为保证金，开通后可从资金或现货账户划入。':'开通资金和现货账户后，即可申请充值、划转并参与站内交易。'}}</p>
<button v-if="!status.openings.some(o=>o.status==='disabled'&&(!opened?o.account_type!=='contract':o.account_type==='contract'))" class="primary" @click="begin(opened?'contract':'open')">{{opened?'开通合约交易':'立即开户'}}</button><p v-else class="amber">账户已停用，请联系管理员</p>
</section>
<template v-else>
<section class="hero">
<div><small>{{kind?kinds[kind]:'站内总资产'}}估值（USDT）</small><strong>≈ {{money(value.toFixed(2))}}</strong>
<small>按账面净额估算，不含模拟资产及浮动盈亏。</small>
<p v-if="missing.length" class="amber">{{missing.join('、')}} 缺少有效行情，未计入估值</p>
<div class="buttons"><button class="primary" @click="begin('deposit')"><ArrowDownLeft :size="17"/>充值</button><button @click="begin('withdraw')"><ArrowUpRight :size="17"/>提现</button><button @click="begin('transfer','USDT',kind||'funding',kind&&kind!=='funding'?'funding':'spot')"><ArrowLeftRight :size="16"/>划转</button></div></div>
<div v-if="!kind" class="allocation"><div class="ring" :style="{background:ring}"></div><div><p v-for="d in distribution" :key="d.type"><i :style="{background:colors[d.type]}"></i>{{kinds[d.type]}} <b>{{money(d.value.toFixed(2))}}</b></p></div></div>
</section>
<div v-if="!kind" class="pockets">
<RouterLink v-for="d in distribution" :key="d.type" :to="'/assets/'+d.type"><span class="row"><component :is="icons[d.type]" :size="18" :style="{color:colors[d.type]}"/>{{kinds[d.type]}}<ChevronRight class="push" :size="16"/></span>
<b v-if="d.type==='contract'&&!status.contract_opened" class="green">去开通</b><b v-else>{{money(d.value.toFixed(2))}} <small>USDT</small></b></RouterLink>
</div>
</template></template>
<div class="empty" v-else-if="busy">加载中…</div>
<template v-if="view!=='history'&&(view==='simulation'||opened&&(view!=='contract'||status?.contract_opened))">
<section>
<div class="filters"><h2>资产明细</h2><label><input type="checkbox" v-model="hide"/>隐藏零余额</label><input placeholder="搜索币种" aria-label="搜索币种" v-model="search"/></div>
<div class="scroll"><table><thead><tr><th>币种</th><th v-if="!kind&&view!=='simulation'">账户</th><th>总额</th><th>可用</th><th>冻结</th><th v-if="kind==='contract'">保证金 / 缺口</th><th>操作</th></tr></thead>
<tbody><tr v-for="a in visible" :key="a.type+a.asset"><td><b>{{a.asset}}</b><small v-if="!a.enable"> 已停用</small></td><td v-if="!kind&&view!=='simulation'">{{kinds[a.type]}}</td>
<td>{{money(a.balance)}}</td><td class="green">{{money(a.available)}}</td><td>{{money(a.frozen)}}</td><td v-if="kind==='contract'">{{money(a.margin)}} / {{money(a.deficit)}}</td>
<td><template v-if="a.type==='funding'"><button @click="begin('deposit',a.asset)">充值</button><button @click="begin('withdraw',a.asset)">提现</button></template><button v-else @click="trade(a.type,a.asset)">交易</button><button v-if="view!=='simulation'" class="green" @click="begin('transfer',a.asset,a.type,a.type==='funding'?'spot':'funding')">划转</button></td>
</tr></tbody></table><div v-if="!visible.length" class="empty">暂无匹配资产</div></div></section>
<MoneyHistory :key="view" v-if="kind||view==='simulation'" :kind="kind??'simulation'" :assets="assets"/>
</template>
</template>
</div>
</template>
<style scoped>
.wallet{max-width:1180px}.title{justify-content:start}.title small{margin-left:auto;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.title h1{flex:none}
.asset-nav,.buttons,.filters,.allocation,.allocation p{display:flex;align-items:center;gap:12px}.asset-nav{overflow:auto;border-bottom:1px solid var(--line);gap:24px;margin-bottom:22px}.asset-nav a{padding:12px 0;white-space:nowrap;color:var(--muted);border-bottom:2px solid transparent}.asset-nav .on{color:var(--green);border-color:currentColor}
.hero{padding:30px;display:flex;justify-content:space-between;align-items:center;gap:20px;background:radial-gradient(ellipse at top right,#13383255,transparent 60%),var(--surface)}
.hero strong{display:block;font-size:clamp(26px,3vw,36px);margin:7px 0;overflow-wrap:anywhere}.buttons{margin-top:20px;flex-wrap:wrap}.buttons button:not(.primary){padding:9px 16px;background:var(--line)}
.allocation{gap:30px;min-width:40%;justify-content:center}.allocation p{color:var(--muted);font-size:13px}.allocation b{margin-left:auto;padding-left:16px;color:#eee}.allocation i{width:8px;height:8px;border-radius:50%}.ring{width:114px;aspect-ratio:1;border-radius:50%;mask:radial-gradient(circle,transparent 53%,black 54%)}
.pockets{display:grid;grid-template-columns:repeat(3,1fr);gap:14px}.pockets a{border:1px solid var(--line);border-radius:11px;padding:20px;background:var(--surface);color:var(--muted);min-width:0}.pockets a:hover{border-color:var(--green)}.pockets b{display:block;color:white;font-size:19px;margin-top:14px;overflow-wrap:anywhere}
.filters{padding:12px 18px;flex-wrap:wrap}.filters h2{margin-right:auto}.filters input{width:130px;padding:7px 10px}.filters label{display:flex;align-items:center;gap:6px}.filters label input{width:14px;accent-color:var(--green);margin:0}.onboard{padding:45px;text-align:center}.onboard p{color:var(--muted);margin-bottom:24px}
@media(max-width:780px){.hero{align-items:stretch;flex-direction:column;padding:18px}.allocation{justify-content:start}.pockets{grid-template-columns:1fr;gap:6px}.pockets a{display:flex;justify-content:space-between;align-items:center;padding:14px}.pockets b{font-size:15px;margin:0}.buttons{gap:6px}.filters{gap:6px}.filters h2{width:100%}.asset-nav{gap:17px}.ring{width:76px}.allocation{gap:15px}}
</style>
