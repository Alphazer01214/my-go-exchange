<script setup lang="ts">
import {onMounted,onUnmounted,ref,computed} from 'vue'
import {Orbit,LayoutDashboard,Users,ArrowDownLeft,ArrowUpRight,ArrowLeftRight,BookOpen,ClipboardList,ShieldCheck,LogOut,Menu,X,Eye,EyeOff,LockKeyhole,UserRound,ArrowRight} from '@lucide/vue'
import {login,logout,clear,notice,request,toast,token,username} from './api'
import {pages,type Page} from './model'
import Dashboard from './Dashboard.vue'
import Records from './Records.vue'
const icons={dashboard:LayoutDashboard,members:Users,deposits:ArrowDownLeft,withdrawals:ArrowUpRight,transfers:ArrowLeftRight,transactions:BookOpen,logs:ClipboardList,security:ShieldCheck}
const hash=ref(location.hash.slice(1)),sidebar=ref(false)
const page=computed(()=>Object.hasOwn(pages,hash.value.split('?')[0]??'')?hash.value.split('?')[0] as Page:'dashboard')
function navigate(){hash.value=location.hash.slice(1);sidebar.value=false;error.value='';password.value=next.value=repeat.value='';show.value=false}
const name=ref(''),password=ref(''),next=ref(''),repeat=ref(''),error=ref(''),busy=ref(false),show=ref(false)
async function submit(){
 if(busy.value)return
 busy.value=true;error.value=''
 try{
 if(!token.value){await login(name.value.trim(),password.value);password.value='';show.value=false;location.hash='dashboard'}
 else{
 if(next.value!==repeat.value)throw Error('两次新密码不一致')
 const len=new TextEncoder().encode(next.value).length
 if(len<12||len>72||next.value===password.value)throw Error('新密码须为 12 至 72 字节，并与当前密码不同')
 await request('password',{current_password:password.value,new_password:next.value})
 clear();password.value=next.value=repeat.value='';toast('密码已修改，请重新登录')
 }
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
async function signout(){
 if(busy.value)return
 busy.value=true;await logout();navigate();busy.value=false
}
onMounted(async()=>{
 addEventListener('hashchange',navigate)
 if(token.value)try{username.value=(await request<{username:string}>('me')).username}catch(e){clear();error.value=(e as Error).message}
})
onUnmounted(()=>removeEventListener('hashchange',navigate))
</script>
<template>
<div v-if="!token" class="login">
<div class="sky">
<div class="logo"><Orbit/>Orbit <span>ADMIN</span></div>
<svg viewBox="-340 -340 680 680" aria-hidden="true">
<defs><radialGradient id="glow" cx=".3" cy=".18" r=".9"><stop stop-color="#aaffdb"/><stop offset=".38" stop-color="#20ceaa"/><stop offset=".85" stop-color="#0a433e"/><stop offset="1" stop-color="#082832"/></radialGradient></defs>
<g transform="rotate(-32)" fill="none" stroke="#73f7d1" stroke-width="1.2"><ellipse v-for="i in 17" :key="i" :rx="142+i*12" :ry="58+i*7" :opacity=".65-i*.03"/>
<circle r="129" fill="url(#glow)" stroke="none"/><path v-for="i in 17" :key="'arc'+i" :d="'M -'+(142+i*12)+' 0 a '+(142+i*12)+' '+(58+i*7)+' 0 0 0 '+(284+i*24)+' 0'" :opacity=".95-i*.04"/>
<circle :cx="286" cy="0" r="13" fill="url(#glow)"/><circle cx="-204" cy="-110" r="6" fill="#d7fff0"/></g></svg>
<div class="sky-caption">ORBIT &nbsp; / &nbsp; EXCHANGE OPERATIONS</div>
</div>
<form class="loginbox" @submit.prevent="submit">
<div class="logo compact"><Orbit/>Orbit</div>
<div class="eyebrow">ORBIT ADMIN</div><h1>登录管理控制台</h1>
<label>管理员账号<div class="input"><UserRound/><input autocomplete="username" v-model.trim="name" placeholder="请输入管理员账号" required maxlength="64"/></div></label>
<label>密码<div class="input"><LockKeyhole/><input autocomplete="current-password" :type="show?'text':'password'" v-model="password" placeholder="请输入密码" required/><button type="button" @click="show=!show" :aria-label="show?'隐藏密码':'显示密码'"><EyeOff v-if="show"/><Eye v-else/></button></div></label>
<p class="error" role="alert" v-if="error">{{error}}</p>
<button class="primary loginbtn" :disabled="busy">{{busy?'正在验证…':'登录'}}<ArrowRight/></button>
<small><ShieldCheck/> 仅限已授权的管理员访问</small>
</form></div>
<div v-else-if="username" class="shell">
<div v-if="sidebar" class="veil" @click="sidebar=false"></div>
<aside :class="{visible:sidebar}"><div class="logo"><Orbit/>Orbit <span>ADMIN</span><button class="compact" aria-label="关闭导航" @click="sidebar=false"><X/></button></div>
<nav>
<template v-for="(label,k) in pages" :key="k"><small v-if="k==='deposits'">资金管理</small><small v-if="k==='logs'">系统</small>
<a :href="'#'+k" :class="{active:k===page}" @click="sidebar=false"><component :is="icons[k]"/>{{label}}</a></template>
</nav>
<div class="identity"><b>{{username.slice(0,1).toUpperCase()}}</b><div><strong>{{username}}</strong><small>管理员</small></div><button title="退出登录" aria-label="退出登录" :disabled="busy" @click="signout"><LogOut/></button></div>
</aside>
<main><header><button class="compact" aria-label="打开导航" @click="sidebar=true"><Menu/></button><span>管理控制台</span><span>/</span>{{pages[page]}} <a href="#security"><ShieldCheck/> {{username}}</a></header>
<div class="content"><Dashboard v-if="page==='dashboard'"/>
<template v-else-if="page==='security'"><h1>账户安全</h1><form class="panel change" @submit.prevent="submit"><h2>修改登录密码</h2><small>密码须为 12 至 72 字节。修改后需重新登录。</small>
<label>当前密码<input type="password" autocomplete="current-password" required v-model="password"/></label>
<label>新密码<input type="password" autocomplete="new-password" required v-model="next"/></label>
<label>确认新密码<input type="password" autocomplete="new-password" required v-model="repeat"/></label>
<p class="error" role="alert" v-if="error">{{error}}</p><button class="primary" :disabled="busy">保存修改</button></form></template>
<Records v-else :key="hash" :page="page"/>
</div></main></div>
<div v-else class="empty">正在验证登录状态…</div>
<div class="toast" v-if="notice" role="status">{{notice}}</div>
</template>
