import Decimal from 'decimal.js'
export const pages={dashboard:'工作台',members:'会员管理',deposits:'入金审核',withdrawals:'出金审核',transfers:'划转记录',transactions:'资产流水',logs:'操作日志',security:'账户安全'} as const
export type Page=keyof typeof pages
export type List=Exclude<Page,'dashboard'|'security'>
export const statuses:Record<string,string>={pending:'待审核',completed:'已完成',cancelled:'已撤回',rejected:'已拒绝',success:'成功',failed:'失败'}
export const accounts:Record<string,string>={spot:'现货',funding:'资金',contract:'合约'}
export const actions:Record<string,string>={'fund.approve':'审核通过','fund.reject':'审核拒绝','admin.create':'创建管理员','admin.login':'管理员登录','admin.logout':'管理员退出','admin.password':'修改密码'}
export const types:Record<string,string>={deposit:'充值',withdraw:'提现',transfer_in:'划入',transfer_out:'划出',perpetual:'合约成交',exchange:'现货成交',liquidation:'强平',funding:'资金费',test_grant:'历史初始资金'}
export interface Item{
 id:number; username?:string;email?:string;created_at:number;last_login_at?:number;openings?:{account_type:string;status:string;opened_at:number}[];
 member_id?:number;asset?:string;status?:string;amount?:string;reason?:string;address?:string;kind?:string;client_id?:string;reviewer_id?:number;reviewed_at?:number;account_id?:number
 from_type?:string;to_type?:string;from_available?:string;to_available?:string;balance?:string;fee?:string;tx_type?:string;message?:string;admin_id?:number;request_id?:number;action?:string
}
export interface Account{type:string;asset:string;is_simulation:boolean;balance:string;available:string;frozen:string;margin:string;deficit:string;enable:boolean}
export type Results={total:number}&Record<List,Item[]>
export const size=20
export function date(value?:number){return value?new Date(value).toLocaleString('zh-CN',{hour12:false}):'—'}
export function money(value?:string){
 if(!value)return '—'
 const [a,b]=new Decimal(value).toFixed().split('.')
 return a!.replace(/\B(?=(\d{3})+(?!\d))/g,',')+(b?'.'+b:'')
}
export function range(start:string,end:string){
 const q=new URLSearchParams()
 if(start&&end&&end<start)throw Error('结束日期不能早于开始日期')
 if(start)q.set('start',String(new Date(start+'T00:00:00').getTime()))
 if(end){const d=new Date(end+'T00:00:00');d.setDate(d.getDate()+1);q.set('end',String(d.getTime()))}
 return q
}
