<script setup lang="ts">
import {ref,computed,onUnmounted} from 'vue'
import {Search,RefreshCw,Files,ChevronLeft,ChevronRight} from '@lucide/vue'
import {request} from './api'
import {pages,statuses,actions,types,accounts,date,money,size,range,type Results,type Item,type List} from './model'
import Detail from './Detail.vue'
const props=defineProps<{page:List}>()
const query=new URLSearchParams(location.hash.split('?')[1])
const approval=computed(()=>props.page==='deposits'||props.page==='withdrawals')
const rows=ref<Item[]>([]),total=ref(0),pageNo=ref(1),busy=ref(false),error=ref(''),selected=ref<Item>()
const person=ref(query.get('member_id')??''),asset=ref(''),status=ref(query.get('status')??''),start=ref(''),end=ref(''),type=ref('')
const headers:Record<List,string[]>={
 members:['UID','用户名','邮箱','已开通账户','注册时间','最近登录',''],
 deposits:['申请编号','会员 UID','币种','入金金额','状态','申请时间',''],
 withdrawals:['申请编号','会员 UID','币种','出金金额','状态','申请时间',''],
 transfers:['划转编号','会员 UID','币种','划转方向','金额','时间',''],
 transactions:['流水编号','会员 UID','币种','类型','变动金额','变动后余额','时间',''],
 logs:['日志编号','管理员 ID','操作','关联申请','备注','时间','']
}
let version=0,applied=''
function search(reset=false){
 if(reset){person.value=asset.value=status.value=start.value=end.value=type.value=''}
 try{
 const q=range(start.value,end.value)
 if(person.value)q.set(props.page==='members'&&!/^\d+$/.test(person.value)?'q':props.page==='logs'?'admin_id':'member_id',person.value)
 if(asset.value)q.set('asset',asset.value.toUpperCase())
 if(status.value)q.set('status',status.value)
 if(type.value)q.set(props.page==='logs'?'action':'tx_type',type.value)
 applied=q.toString()
 void load(1)
 }catch(e){error.value=(e as Error).message}
}
async function load(n:number,quiet=false){
 const id=++version
 if(!quiet)busy.value=true
 try{
 const result=await request<Results>(props.page+'?page='+n+'&size='+size+'&'+applied)
 if(id!==version)return
 if(n>1&&!result[props.page].length){void load(n-1);return}
 rows.value=result[props.page];total.value=result.total;pageNo.value=n;error.value=''
 }catch(e){if(id===version)error.value=(e as Error).message}
 finally{if(id===version)busy.value=false}
}
search()
const timer=setInterval(()=>{if(approval.value&&!document.hidden&&!busy.value&&!selected.value)void load(pageNo.value,true)},15000)
onUnmounted(()=>{version++;clearInterval(timer)})
</script>
<template>
<div class="heading"><h1>{{pages[page]}}</h1><small>共 {{total.toLocaleString()}} 条</small><button class="outline" :disabled="busy" @click="load(pageNo)"><RefreshCw/>刷新</button></div>
<section class="panel">
<form class="filters" @submit.prevent="search()">
<div class="input"><Search/><input v-model.trim="person" :placeholder="page==='members'?'UID、用户名或邮箱':page==='logs'?'管理员 ID':'会员 UID'" :inputmode="page==='members'?'text':'numeric'"/></div>
<input v-if="!['members','logs'].includes(page)" class="coin" v-model.trim="asset" placeholder="币种"/>
<select v-if="approval" v-model="status" aria-label="审核状态"><option value="">全部状态</option><option value="pending">待审核</option><option value="completed">已完成</option><option value="rejected">已拒绝</option><option v-if="page==='withdrawals'" value="cancelled">已撤回</option></select>
<select v-if="page==='logs'||page==='transactions'" v-model="type" aria-label="类型"><option value="">全部类型</option><option v-for="(label,k) in page==='logs'?actions:types" :key="k" :value="k">{{label}}</option></select>
<div v-if="page!=='members'" class="line dates"><input type="date" v-model="start" aria-label="开始日期"/>至<input type="date" v-model="end" aria-label="结束日期"/></div>
<button class="primary" :disabled="busy">查询</button><button type="button" @click="search(true)">重置</button>
</form>
<p class="error" v-if="error" role="alert">{{error}}</p>
<div class="scroll">
<table><thead><tr><th v-for="title in headers[page]" :key="title">{{title}}</th></tr></thead>
<tbody><tr v-for="r in rows" :key="r.id">
<td class="muted">#{{r.id}}</td>
<template v-if="page==='members'">
<td><b>{{r.username}}</b></td><td>{{r.email}}</td><td><span v-for="o in r.openings" :key="o.account_type" class="tag" :class="{completed:o.status==='opened'}">{{accounts[o.account_type]}}{{o.status==='disabled'?' · 停用':''}}</span><small v-if="!r.openings?.length">未开户</small></td><td>{{date(r.created_at)}}</td><td>{{date(r.last_login_at)}}</td>
</template>
<template v-else-if="page==='logs'"><td>#{{r.admin_id}}</td><td>{{actions[r.action!]||r.action}}</td><td>{{r.request_id?'#'+r.request_id:'—'}}</td><td class="truncate">{{r.reason||'—'}}</td><td>{{date(r.created_at)}}</td></template>
<template v-else>
<td><a :href="'#members?member_id='+r.member_id">#{{r.member_id}}</a></td><td><b>{{r.asset}}</b></td>
<template v-if="approval"><td>{{money(r.amount)}}</td><td><span :class="['tag',r.status]">{{statuses[r.status!]||r.status}}</span></td></template>
<template v-else-if="page==='transfers'"><td>{{accounts[r.from_type!]}} → {{accounts[r.to_type!]}}</td><td>{{money(r.amount)}}</td></template>
<template v-else><td>{{types[r.tx_type!]||r.tx_type}}</td><td :class="r.amount?.startsWith('-')?'negative':'positive'">{{money(r.amount)}}</td><td>{{money(r.balance)}}</td></template>
<td>{{date(r.created_at)}}</td>
</template>
<td><button class="link" @click="selected=r">{{approval&&r.status==='pending'?'审核':'详情'}}</button></td></tr></tbody></table>
<div v-if="!rows.length" class="empty"><Files/>{{busy?'正在查询…':'没有匹配的记录'}}</div></div>
<div class="paging"><small>每页 {{size}} 条</small><button :disabled="busy||pageNo===1" @click="load(pageNo-1)" aria-label="上一页"><ChevronLeft/></button>{{pageNo}} / {{Math.max(1,Math.ceil(total/size))}}<button :disabled="busy||pageNo*size>=total" @click="load(pageNo+1)" aria-label="下一页"><ChevronRight/></button></div>
</section>
<Detail v-if="selected" :row="selected" :page="page" @close="selected=undefined;load(pageNo)"/>
</template>
