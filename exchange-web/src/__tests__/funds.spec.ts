import {expect,it} from 'vitest'
import {money,validateAmount} from '../funds'
it('资金金额使用十进制步长和可用额度',()=>{
 expect(validateAmount('1.002','0.001','1.002')).toBe('')
 expect(validateAmount('1.002','0.01')).toContain('整数倍')
 expect(validateAmount('0.300000000000000001','0.000000000000000001','0.3')).toContain('超过')
 for(const raw of ['','0','-1','1e3','1.0000000000000000001'])expect(validateAmount(raw,'1')).not.toBe('')
 expect(money('100000000.000000000000000001')).toBe('100,000,000.000000000000000001')
})
