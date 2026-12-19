import {describe,it,expect} from 'vitest'
import {invalidPrizes,validPrizePool} from '../managementValidation'
import type {CardTemplate} from '@/api/rewards'
import type {DailyLotteryPrize} from '@/api/dailyLottery'
const template={id:1,published:true} as CardTemplate
const prize=(id:string):DailyLotteryPrize=>({id,name:id,weight:1,reward_amount:0,enabled:true})
describe('management form validation',()=>{
 it('enforces valid prize rows and pool constraints independently of visible controls',()=>{
  expect(validPrizePool([prize('a'),prize('b')],[template])).toBe(true)
  expect(validPrizePool([prize('a')],[template])).toBe(false)
  expect(validPrizePool([{...prize('a'),weight:600000000},{...prize('b'),weight:600000000}],[template])).toBe(false)
  expect(validPrizePool([{...prize('a'),enabled:false},{...prize('b'),enabled:false}],[template])).toBe(false)
  expect(invalidPrizes([{...prize('a'),card_template_id:-1},{...prize('b'),card_template_id:1,reward_amount:1},{...prize('c'),weight:0.1}], [template])).toHaveLength(3)
  expect(invalidPrizes([{...prize('a'),card_template_id:1}], [{...template,published:false}])).toHaveLength(1)
  expect(invalidPrizes([{...prize('a'),card_template_id:1}], [template])).toHaveLength(0)
 })
})
