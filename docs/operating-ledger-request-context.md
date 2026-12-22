# 请求来源快照及订阅权益抵扣修复（本地开发增量）

迁移262和本轮代码将每笔新settle的原余额额度、原订阅额度、实际余额额度、实际订阅额度、权益抵扣、账号ID、模型、订阅来源摘要和权益结算回执摘要保存为不可变事实。它们是原计费单位，不是人民币收入或实际采购成本。

修复：原实现只以原BalanceCost减实际BalanceCost计算权益抵扣，会漏记订阅消费中的权益抵扣。现改为原余额+原订阅-实际余额-实际订阅；单笔和批量同用一个函数，数据库验证守恒。真实扣费策略、权益优先级和订阅用量更新沿用原实现。

账本事实、来源快照、原去重、权益回执与实际扣费同事务；快照保存失败使原事务完整回滚，原key可安全重试。已完成请求不会因重试或当下订阅过期而重写快照。历史请求缺少的快照不按现有订阅或权益卡配置倒填。

## 读接口

GET `/api/v1/admin/operating-ledger/request-facts?target_type=wallet&target_id=<钱包ID>`，需要`ledger:read`，沿用50项稳定分页。

金额和ID为字符串；每项包含billing_fact_id、wallet_id、api_key_id、request_id、phase、event_id（可为null）、balance_credit、benefit_credit、subscription_credit、原/实扣credit、model、account_id、subscription_id/snapshot、reward_receipt_id/snapshot及context_status。

`context_status=unknown`说明没有原事务快照；`captured`仅表示来源已记录。recognized_revenue和actual_cost仍null，reason说明来源快照不等于财务凭证。不输出认证、完整码、订阅备注或支付敏感内容。

capabilities新增`request_context_snapshots`，按实际读权限裁剪。月报新增同一数据库快照中的`request_contexts`：settlements、captured_contexts、missing_contexts、benefit_requests、subscription_requests、missing_subscription_source、missing_reward_receipt。complete继续false；这些数量不能证明完整收入、成本、利润或财务政策已采用。旧report版本仍返回原快照。

当前上下文捕获覆盖新单笔/批量settle；图片阶段无此订阅/权益元数据，计入missing_contexts。该缺口保持显式，不造已捕获状态。持久化订阅身份及权益结算摘要不是收入分摊：订阅购买、外币实收、退款结算、完整财务cutover仍需后续实现/验收。

## 本轮测试边界

真实PostgreSQL测试注入明确的权益capture夹具后走原Apply/ApplyBatch、真实权益回执及订阅用量写入，验证原额度=实扣+权益、单笔/批量、同键不重复、immutable、强制快照写入失败时扣费与去重全部回滚、旧报表不变。未通过真实登录页面产生权益，不称用户认证E2E。
