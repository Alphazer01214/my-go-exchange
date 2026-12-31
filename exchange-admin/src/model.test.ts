import {describe,it,expect} from 'vitest'
import {range,money} from './model'
describe('管理端金额和日期',()=>{
 it('保留大额和负数完整精度',()=>{
 expect(money('12345678901234567890.001000')).toBe('12,345,678,901,234,567,890.001')
 expect(money('-0.000000000000000001')).toBe('-0.000000000000000001')
 })
 it('结束时间包含本地当日，拒绝倒序日期',()=>{
 expect(range('2026-12-01','2026-12-31').get('end')).toBe(String(new Date(2027,0,1).getTime()))
 expect(()=>range('2026-12-02','2026-12-01')).toThrow()
 })
})
