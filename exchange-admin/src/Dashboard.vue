<script setup lang="ts">
import {ref,computed,onUnmounted} from 'vue'
import {RefreshCw,Users,ArrowDownLeft,ArrowUpRight,ArrowRight,Inbox,Activity,ClipboardList} from '@lucide/vue'
import {request} from './api'
import {date,money,actions,type Item,type Results} from './model'
interface Stats{members:number;pending_deposits:number;pending_withdrawals:number;day_start:number;today:{asset:string;kind:string;amount:string;count:number}[]}
const stats=ref<Stats>(),pending=ref<Item[]>([]),logs=ref<Item[]>([]),error=ref(''),busy=ref(false),updated=ref('')
const cards=computed(()=>[
 {title:'注册会员',value:stats.value?.members,page:'members',icon:Users},
 {title:'待审核入金',value:stats.value?.pending_deposits,page:'deposits?status=pending',icon:ArrowDownLeft},
 {title:'待审核出金',value:stats.value?.pending_withdrawals,page:'withdrawals?status=pending',icon:ArrowUpRight}
])
async function load(){
 if(busy.value)return
 busy.value=true
 try{
 const [d,a,b,l]=await Promise.all([request<Stats>('dashboard'),request<Results>('deposits?status=pending&size=5'),request<Results>('withdrawals?status=pending&size=5'),request<Results>('logs?size=5')])
 stats.value=d;pending.value=[...a.deposits,...b.withdrawals].sort((x,y)=>y.id-x.id).slice(0,5);logs.value=l.logs
 updated.value=new Date().toLocaleTimeString('zh-CN');error.value=''
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
void load()
const timer=setInterval(()=>{if(!document.hidden)void load()},15000)
onUnmounted(()=>clearInterval(timer))
</script>
<template>
<div class="heading"><h1>工作台</h1><small>{{updated?'更新于 '+updated:''}}</small><button class="outline" @click="load" :disabled="busy"><RefreshCw/>刷新</button></div>
<p v-if="error" role="alert" class="error">{{error}}</p>
<div class="metrics"><a v-for="card in cards" class="panel" :key="card.title" :href="'#'+card.page"><div class="line"><i><component :is="card.icon"/></i>{{card.title}}<ArrowRight class="push"/></div><strong>{{ card.value?.toLocaleString('en-US')??'—' }}</strong><small>{{card.page==='members'?'位会员':'笔申请'}}</small></a></div>
<div class="dash"><section class="panel"><div class="line block"><Inbox/><h2>待审核申请</h2><span class="push">最近 5 笔</span></div>
<div v-if="!pending.length" class="empty"><Inbox/>{{busy?'加载中…':'暂无待审核申请'}}</div>
<a class="activity" v-for="r in pending" :key="r.id" :href="'#'+(r.kind==='deposit'?'deposits':'withdrawals')+'?status=pending&member_id='+r.member_id">
<div><strong>{{r.kind==='deposit'?'入金':'出金'}} #{{r.id}}</strong><small>UID {{r.member_id}} · {{date(r.created_at)}}</small></div>
<b class="push">{{money(r.amount)}} {{r.asset}}</b><ArrowRight/></a>
</section>
<section class="panel"><div class="line block"><Activity/><h2>今日出入金</h2><span class="push">已通过</span></div>
<div v-if="!stats?.today.length" class="empty"><Activity/>暂无已通过的申请</div>
<div v-for="t in stats?.today" :key="t.asset+t.kind" class="activity"><span :class="t.kind==='deposit'?'positive':'negative'">{{t.kind==='deposit'?'入金':'出金'}}</span><div>{{t.asset}}<small>{{t.count}} 笔</small></div><strong class="push">{{money(t.amount)}}</strong></div>
</section>
</div>
<section class="panel"><div class="line block"><ClipboardList/><h2>最近操作</h2><a href="#logs" class="push">全部日志 <ArrowRight/></a></div>
<div class="empty" v-if="!logs.length">暂无操作记录</div>
<div v-for="r in logs" :key="r.id" class="activity"><span class="dot"></span><div>{{actions[r.action!]||r.action}} {{r.request_id?' · #'+r.request_id:''}}<small>管理员 #{{r.admin_id}}</small></div><small class="push">{{date(r.created_at)}}</small></div></section>
</template>
