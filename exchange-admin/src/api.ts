import {ref} from 'vue'
const key='orbit-admin-token'
export const token=ref(sessionStorage.getItem(key)||'')
export const username=ref('')
export const notice=ref('')
let timer:number
export function toast(text:string){
 notice.value=text;clearTimeout(timer);timer=window.setTimeout(()=>notice.value='',4500)
}
const errors:Record<string,string>={
 'invalid administrator credentials':'管理员账号或密码有误，或会话已失效',
 'invalid administrator request':'请检查输入内容与筛选条件',
 'invalid funding request':'申请参数有误，拒绝申请需要填写原因',
 'funding request already reviewed':'这笔申请已处理，请刷新列表',
 'funding account or asset disabled':'资金账户或币种已停用',
 'invalid or expired token':'登录已过期，请重新登录',
 'too many login requests':'登录请求过多，请稍后重试',
 'record not found':'未找到记录',
 'account disabled':'账户已停用'
}
export function clear(){
 token.value='';username.value='';sessionStorage.removeItem(key)
}
export async function request<T>(path:string,body?:unknown):Promise<T>{
 const t=token.value
 const res=await fetch('/api/v1/admin/'+path,{method:body===undefined?'GET':'POST',headers:{'Content-Type':'application/json',...(t?{Authorization:'Bearer '+t}:{})},body:JSON.stringify(body),signal:AbortSignal.timeout(15000)}).catch(()=>{throw Error('连接超时，请检查服务并刷新确认处理结果')})
 const data=await res.json().catch(()=>null)
 if(t!==token.value)throw Error('会话已变更')
 if(!res.ok||!data||data.code!==0){
 if(res.status===401&&t&&path!=='password'){clear();toast('会话已失效，请重新登录')}
 throw Error(errors[data?.message]||data?.message||'服务暂不可用')
 }
 return data.data as T
}
export async function login(name:string,password:string){
 const result=await request<{token:string;admin:{username:string}}>('login',{username:name,password})
 username.value=result.admin.username;sessionStorage.setItem(key,result.token);token.value=result.token
}
export async function logout(){
 try{await request('logout',{})}catch{toast('本地已退出，服务端注销未确认')}finally{clear()}
}
