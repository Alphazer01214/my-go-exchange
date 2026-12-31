<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {X,Check,ArrowRight} from '@lucide/vue'
import {request,toast} from './api'
import {accounts,date,money,statuses,actions,types,type Item,type List,type Account} from './model'
const props=defineProps<{page:List;row:Item}>()
const emit=defineEmits(['close'])
const dialog=ref<HTMLDialogElement>(),item=ref(props.row),balances=ref<Account[]>([]),error=ref(''),loading=ref(true),busy=ref(false)
const decision=ref<''|'approve'|'reject'>(''),reason=ref('')
const review=computed(()=>['deposits','withdrawals'].includes(props.page))
const title=computed(()=>({deposits:'入金申请',withdrawals:'出金申请',members:'会员详情',transfers:'划转详情',transactions:'流水详情',logs:'操作详情'})[props.page])
const path=props.page+'/'+props.row.id
const fields=computed(()=>{
 const r=item.value
 const entries:Record<string,string|number|undefined>={
 '会员 UID':r.member_id,'管理员 ID':r.admin_id,'用户名':r.username,'邮箱':r.email,'最近登录':r.username?date(r.last_login_at):undefined,'账户 ID':r.account_id,'币种':r.asset,
 '收款信息':r.address,'申请状态':r.status?statuses[r.status]||r.status:undefined,'业务编号':r.client_id,'操作':r.action?actions[r.action]||r.action:undefined,'关联申请':r.request_id,
 '划转方向':r.from_type?accounts[r.from_type]+' → '+accounts[r.to_type!]:undefined,'转出后可用':r.from_available,'转入后可用':r.to_available,
 '流水类型':r.tx_type?types[r.tx_type]||r.tx_type:undefined,'余额':r.balance,'手续费':r.fee,'关联信息':r.message,
 '创建时间':date(r.created_at),'处理时间':r.reviewed_at?date(r.reviewed_at):undefined,'审核人 ID':r.reviewer_id,'备注':r.reason
 }
 return Object.entries(entries).filter(([,v])=>v!==undefined&&v!=='')
})
async function load(){
 loading.value=true;error.value=''
 try{
 if(review.value)item.value=await request<Item>(path)
 if(props.page==='members'){
 const [m,data]=await Promise.all([request<Item>(path),request<{accounts:Account[]}>(path+'/accounts')])
 item.value=m;balances.value=data.accounts
 }
 }catch(e){error.value=(e as Error).message}
 finally{loading.value=false}
}
onMounted(()=>{dialog.value?.showModal();void load()})
async function submit(){
 if(!decision.value||busy.value||decision.value==='reject'&&!reason.value.trim())return
 busy.value=true
 try{await request(path+'/'+decision.value,{reason:reason.value.trim()});toast(title.value+' #'+item.value.id+(decision.value==='approve'?' 已通过':' 已拒绝'));emit('close')}
 catch(e){decision.value='';error.value=(e as Error).message}
 finally{busy.value=false}
}
</script>
<template>
<dialog ref="dialog" :class="{large:page==='members'}" @cancel.prevent="!busy&&emit('close')">
<div class="line block"><h2>{{title}} · #{{item.id}}</h2><button :disabled="busy" class="push" aria-label="关闭" @click="emit('close')"><X/></button></div>
<div v-if="loading" class="empty">加载中…</div>
<div v-else-if="error" class="error">{{error}} <button @click="load">重新核对</button></div>
<template v-else>
<div class="detail">
<strong v-if="item.amount" class="value">{{money(item.amount)}} {{item.asset}}</strong>
<dl><template v-for="[key,value] in fields" :key="key"><dt>{{key}}</dt><dd>{{value}}</dd></template></dl>
<template v-if="page==='members'"><div class="line"><h2>账户资产</h2><a class="push" :href="'#transactions?member_id='+item.id">资金流水 <ArrowRight/></a></div>
<p v-for="o in item.openings" :key="o.account_type">{{accounts[o.account_type]}} · {{o.status==='opened'?'已开通':'已停用'}} · {{date(o.opened_at)}}</p>
<div class="scroll"><table><thead><tr><th>账户</th><th>币种</th><th>余额</th><th>可用</th><th>冻结</th><th>保证金</th><th>缺口</th></tr></thead><tbody><tr v-for="a in balances" :key="String(a.is_simulation)+a.type+a.asset">
<td>{{a.is_simulation?'模拟':accounts[a.type]}}{{a.enable?'':' · 停用'}}</td><td>{{a.asset}}</td><td>{{money(a.balance)}}</td><td>{{money(a.available)}}</td><td>{{money(a.frozen)}}</td><td>{{money(a.margin)}}</td><td>{{money(a.deficit)}}</td>
</tr></tbody></table></div><div v-if="!balances.length" class="empty">暂无资产</div></template>
<template v-if="review&&item.status==='pending'">
<label>审核意见（拒绝时必填）<textarea maxlength="256" v-model="reason" :disabled="!!decision" placeholder="填写审核原因，会员可见"></textarea></label>
<div class="line buttons" v-if="!decision"><button class="reject" @click="decision='reject'">拒绝</button><button class="primary" @click="decision='approve'"><Check/>通过</button></div>
<form v-else @submit.prevent="submit"><p class="warning">{{decision==='reject'?(page==='withdrawals'?'拒绝后将解冻提现金额。':'拒绝后不会入账。'):(page==='withdrawals'?'请确认已完成线下出金。通过后扣减冻结余额，不会自动转账。':'请确认已收到款项。通过后将立即记入资金账户。')}}</p>
<div class="line buttons"><button type="button" :disabled="busy" @click="decision=''">返回修改</button><button :class="decision==='approve'?'primary':'reject'" :disabled="busy||decision==='reject'&&!reason.trim()">{{busy?'处理中…':decision==='approve'?'确认通过':'确认拒绝'}}</button></div></form>
</template></div></template></dialog>
</template>
