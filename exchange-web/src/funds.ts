import {ref,watch} from 'vue'
import {api,session,notify} from './api'
import {D,type Balance} from './orders'
import {NUMBER_PATTERN} from './constant/trading'
export const kinds={funding:'资金账户',spot:'现货账户',contract:'合约账户'} as const
export const actions={open:'开通交易账户',contract:'开通合约交易',deposit:'充值',withdraw:'提现',transfer:'资金划转'} as const
export const states:Record<string,string>={pending:'待审核',completed:'已完成',cancelled:'已撤回',rejected:'已拒绝'}
export type Kind=keyof typeof kinds
export type Action=keyof typeof actions
export type Row=Balance & {type:Kind;enable:boolean}
export interface Rule{symbol:string;step:string;contract:boolean}
export interface Overview{accounts:Row[];net_by_asset:Record<string,string>}
export interface Status{funding_opened:boolean;spot_opened:boolean;contract_opened:boolean;openings:{account_type:Kind;status:string}[]}
export const status=ref<Status>()
export const fundsError=ref('')
export const revision=ref(0)
export const intent=ref<{action:Action;asset:string;from:Kind;to:Kind}>()
export function account<T>(path:string,body?:unknown){
 return api<T>('accounts'+path+(path.includes('?')?'&':'?')+'is_sim=false',body)
}
export function begin(action:Action,asset='USDT',from:Kind='funding',to:Kind='spot'){
 intent.value={action,asset,from,to}
}
let seq=0
export async function refreshStatus(){
 const id=++seq
 if(!session.value)return
 try{
 const res=await account<Status>('/status')
 if(id===seq){status.value=res;fundsError.value=''}
 }catch(e){if(id===seq) fundsError.value=(e as Error).message}
}
watch(()=>session.value?.member.id,()=>{
 status.value=undefined;intent.value=undefined;fundsError.value=''
 void refreshStatus()
},{immediate:true})
export function money(value:string|undefined){
 if(!value)return '—'
 const [whole,frac]=new D(value).toFixed().split('.')
 return whole!.replace(/\B(?=(\d{3})+(?!\d))/g,',')+(frac?'.'+frac:'')
}
export function validateAmount(raw:string,step:string,limit?:string){
 if(!NUMBER_PATTERN.test(raw)||!new D(raw).gt(0))return '请输入大于零的有效金额'
 if(!new D(raw).mod(step).isZero())return '金额须为 '+step+' 的整数倍'
 if(limit!==undefined&&new D(raw).gt(limit))return '超过可用金额'
 return ''
}
export function changed(msg:string){revision.value++;notify(msg)}

