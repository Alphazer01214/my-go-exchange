<script setup lang="ts">
import {computed,onMounted,ref,watch} from 'vue'
import {X,ArrowDownUp,ShieldCheck} from '@lucide/vue'
import {account,actions,changed,intent,kinds,money,refreshStatus,status,validateAmount,type Kind,type Rule,type Overview,type Action} from './funds'
import {D} from './orders'
import {NUMBER_LENGTH,QUICK_AMOUNTS} from './constant/trading'
import {session} from './api'

const dialog=ref<HTMLDialogElement>()
const opts=intent.value!
const userID=session.value?.member.id
const asset=ref(opts.asset), from=ref(opts.from),to=ref(opts.to)
const amount=ref(''),address=ref(''),error=ref(''),accepted=ref(false),busy=ref(false),confirming=ref(false)
const rules=ref<Rule[]>([]),limit=ref<string>(),loading=ref(false)
const required=computed(()=> !status.value?.spot_opened||!status.value?.funding_opened?'open':
 (opts.action==='contract'||(opts.action==='transfer'&&[from.value,to.value].includes('contract')))&&!status.value.contract_opened?'contract':undefined)
const mode=computed<Action>(()=>required.value??opts.action)
const opening=computed(()=>mode.value==='open'||mode.value==='contract')
const transfer=computed(()=>mode.value==='transfer')
const choices=computed(()=>rules.value.filter(r=>!transfer.value||![from.value,to.value].includes('contract')||r.contract))
const rule=computed(()=>choices.value.find(r=>r.symbol===asset.value))
const invalid=computed(()=>!rule.value?'币种不可用':validateAmount(amount.value,rule.value.step,limit.value))
const disabled=computed(()=>busy.value||loading.value||(!opening.value&&(!!invalid.value||mode.value!=='deposit'&&limit.value===undefined||mode.value==='withdraw'&&!address.value.trim())))
const direction=computed(()=>transfer.value?kinds[from.value]+' → '+kinds[to.value]:mode.value==='deposit'?'人工审核后存入资金账户':'从资金账户转出')
let seq=0
async function load(){
 const n=++seq
 limit.value=undefined;error.value='';confirming.value=false;amount.value='';accepted.value=false
 loading.value=true
 try{
 if(!status.value)await refreshStatus()
 if(!status.value)throw new Error('无法获取开户状态')
 if(opening.value)return
 if(!rules.value.length){
 const data=await account<{assets:Rule[]}>('/assets')
 if(n!==seq)return
 rules.value=data.assets
 }
 if(!rule.value){
 const first=choices.value[0]
 if(!first) throw new Error('暂无可用币种')
 asset.value=first.symbol;return
 }
 if(transfer.value){
 const q=new URLSearchParams({from_type:from.value,to_type:to.value,asset:asset.value})
 const data=await account<{available:string}>('/transfer/available?'+q)
 if(n===seq)limit.value=data.available
 }else if(mode.value==='withdraw'){
 const data=await account<Overview>('/overview')
 if(n===seq)limit.value=data.accounts.find(a=>a.type==='funding'&&a.enable&&a.asset===asset.value)?.available??'0'
 }
 }catch(e){if(n===seq)error.value=(e as Error).message}
 finally{if(n===seq)loading.value=false}
}
onMounted(()=>{dialog.value!.showModal();void load()})
watch([asset,from,to,mode],load)
function swap(){[from.value,to.value]=[to.value,from.value]}
function portion(n:number){
 if(!rule.value||!limit.value)return
 const v=new D(limit.value).times(n).div(100)
 amount.value=v.minus(v.mod(rule.value.step)).toFixed()
}
let last='',id=''
async function submit(){
 if(disabled.value||session.value?.member.id!==userID)return
 const action=mode.value
 error.value=''
 if(!opening.value&&!confirming.value){confirming.value=true;return}
 busy.value=true
 try{
 if(opening.value){
 if(!accepted.value)return
 const basic=action==='open'
 status.value=await account(basic?'/open':'/contract/open',{accepted:true,agreement_version:basic?'account-v1':'contract-v1'})
 changed(basic?'交易账户已开通':'合约交易已开通')
 if(opts.action!==action)return
 }else{
 const payload={asset:asset.value,amount:amount.value,...(transfer.value?{from_type:from.value,to_type:to.value}:{channel:'manual',...(action==='withdraw'?{address:address.value.trim()}:{})})}
 const key=action+JSON.stringify(payload)
 if(key!==last){last=key;id=crypto.randomUUID()}
 const result=await account<{id:number}>('/'+action,{...payload,client_id:id})
 changed(transfer.value?'划转成功':actions[action]+'申请 #'+result.id+' 已提交，可在资金记录查看进度')
 }
 if(intent.value===opts)intent.value=undefined
 }catch(e){error.value=(e as Error).message}
 finally{busy.value=false}
}
</script>
<template>
<dialog ref="dialog" class="money-dialog" @cancel="busy?$event.preventDefault():intent=undefined">
<form @submit.prevent="submit">
<div class="row"><h2>{{confirming?'确认':''}}{{actions[mode]}}</h2><button type="button" aria-label="关闭" :disabled="busy" @click="intent=undefined"><X :size="20"/></button></div>
<template v-if="opening">
<ShieldCheck class="green" :size="35"/>
<p v-if="mode==='open'">开通后将创建资金账户和现货账户，初始余额为零。入金和提现均由管理员审核，资产可在本人已开通的账户间划转。</p>
<p v-else>合约使用 USDT 结算。杠杆会放大盈亏，保证金不足可能触发强制平仓。全仓持仓共用保证金，持仓期间可能产生资金费用。</p>
<label class="consent"><input v-model="accepted" type="checkbox" required/>{{mode==='open'?'我已阅读并同意以上开户条款（account-v1）':'我已了解以上风险并同意开通合约（contract-v1）'}}</label>
</template>
<template v-else-if="confirming">
<div class="receipt"><strong>{{money(amount)}} {{asset}}</strong><p>{{direction}}</p><p v-if="mode==='withdraw'">收款信息 · {{address}}</p></div>
<small v-if="mode==='withdraw'">确认后将冻结申请金额。审核通过前可以撤回。</small>
<small v-if="mode==='deposit'">提交后等待管理员核实，审核通过后到账。</small>
<small v-if="transfer">确认后即时到账，请核对转入和转出方向。</small>
<button type="button" :disabled="busy" @click="confirming=false;error=''">返回修改</button>
</template>
<template v-else>
<div v-if="transfer" class="direction">
<label>从<select v-model="from" aria-label="转出账户"><option v-for="(title,k) in kinds" :key="k" :value="k" :disabled="k===to">{{title}}</option></select></label>
<button type="button" aria-label="交换方向" @click="swap"><ArrowDownUp :size="18"/></button>
<label>到<select v-model="to" aria-label="转入账户"><option v-for="(title,k) in kinds" :key="k" :value="k" :disabled="k===from">{{title}}</option></select></label>
</div>
<div v-else class="row"><small>办理方式</small>管理员人工审核</div>
<label>币种<select v-model="asset" aria-label="币种"><option v-for="r in choices" :key="r.symbol">{{r.symbol}}</option></select></label>
<label v-if="mode==='withdraw'">收款信息<input v-model.trim="address" maxlength="256" required placeholder="填写与管理员约定的收款信息"/></label>
<label>金额<input v-model.trim="amount" inputmode="decimal" :maxlength="NUMBER_LENGTH" placeholder="0.00" required /></label>
<div v-if="mode!=='deposit'" class="row"><small>{{transfer?'可划转':'可提现'}}</small><b>{{money(limit)}} {{asset}}</b></div>
<div v-if="limit!==undefined" class="row portions"><button type="button" v-for="p in QUICK_AMOUNTS" :key="p" @click="portion(p)">{{p}}%</button></div>
<small v-if="amount&&invalid" class="red">{{invalid}}</small>
<small v-else-if="rule">金额步长 {{rule.step}} · 手续费 0 {{asset}}</small>
<small v-if="!transfer">本系统仅登记人工出入金，不自动执行链上转账。</small>
</template>
<p v-if="error" class="red" role="alert">{{error}} <button v-if="!confirming" type="button" @click="load">刷新</button></p>
<button class="primary wide" :disabled="disabled||(opening&&(!accepted||!status))">{{busy?'处理中…':loading?'加载中…':opening?(mode==='open'?'确认开户':'确认开通'):confirming?'确认'+actions[mode]:'下一步'}}</button>
</form></dialog>
</template>
<style scoped>
.money-dialog{width:min(440px,95vw)}select{width:100%;margin-top:7px;padding:11px} .direction{display:grid;grid-template-columns:1fr auto 1fr;align-items:end;gap:4px}.direction button{height:44px;color:var(--green)}.consent{display:flex;align-items:center;gap:10px;cursor:pointer}.consent input{width:16px;height:16px;margin:0;accent-color:var(--green)}p{line-height:1.85;margin:0}.receipt{background:var(--input);padding:18px;border-radius:10px}.receipt strong{font-size:23px}.receipt p{color:var(--muted);margin-top:8px}
</style>
