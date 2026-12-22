# 经营核算处理运行控制（开发阶段）

本接口管理事件投影的运行状态。启用处理不代表完整经营核算已经验收，也不把历史余额、支付观察或采购预付当作已确认收入、成本或利润。完整核算和正式财务 cutover 仍未交付，当前不得据此部署。

## 状态与权限

迁移 `260_operating_ledger_runtime.sql` 默认 `inactive`，不会自动启用投影。应用装配启动后台循环，只有 `active` 才处理钱包事件；`paused` 保留原 activation 和钱包快照。事件采集本身沿用原事务，不因暂停投影而关闭。

- `GET /api/v1/admin/operating-ledger/runtime`：需要 `ledger:read`，返回状态、版本、activation、快照钱包数、积压事件/钱包数、失败钱包数和最近尝试/成功时间。
- `POST /api/v1/admin/operating-ledger/runtime/preview` 和 `POST /api/v1/admin/operating-ledger/runtime`：需要独立的 `ledger:runtime`。`ledger:read`、`ledger:shadow`、销售、调整、凭证等权限不继承启停能力。普通管理员和 full_access 沿用现有权限规则。
- `GET /api/v1/admin/operating-ledger/operations/:key?operation=runtime`：原调用者查单，同时复核启停权限。建议运行控制账号同时持有 `ledger:read`。
- capabilities 的 `runtime_control` 根据调用者真实授权裁剪。月报的 `runtime` 与财务数据采用同一数据库快照；其财务总额仍按既有不完整状态返回 unknown/null。

## 预览、提交与查单

先读取 runtime 的 `version`，再提交预览（以下版本为示例）：

```json
{"kind":"activate","reason":"确认本次启用事件处理","expected_versions":{"runtime:1":"1"}}
```

`kind` 只接受 `activate`、`pause`、`resume`。不接受金额、币种等无关字段。提交沿用预览结果中的 token：

```json
{"preview_token":"<预览返回的 UUID>","idempotency_key":"<本次操作唯一标识>"}
```

第一次激活只能从 inactive 进行。暂停只能从 active，恢复只能从 paused。版本冲突应重新读取状态并预览。超时/503 必须先用原操作键查单，再以同一 token/键重试，避免把未知结果当作失败重新发起。

启用在同一事务内短暂取得 users 的 SHARE 表锁，等待已有钱包写入结束后保存所有现存用户的钱包余额、冻结额和事件序号；锁等待上限 2 秒，失败整体回滚。不会改变真实余额，不会覆盖原历史 opening。以后恢复始终沿用第一次 activation 和不可变快照，新用户继续正常事件采集。

## 后台处理与留存

每 5 秒尝试一轮，单轮 10 秒预算，最多 25 钱包，每钱包最多 500 事件和 2 秒预算。多实例采用事务级全局 advisory lock 选出本轮 leader；每个钱包保留独立事务和连续序号 checkpoint。失败钱包记录固定错误码并推进调度游标，后续钱包仍能处理；修复缺失事实后按原 checkpoint 恢复，成功会清除失败标记。暂停允许已开始的钱包事务完成，在下一个钱包前检查状态。进程取消/退出停止循环，应用清理等待 worker 退出后才关闭数据库。

需要至少两个可用数据库连接（本轮 leader 连接与钱包处理连接）；应结合实际连接池和负载验收容量。当前小样本测试不是生产性能承诺。数据库/循环失败只记录固定代码，不输出 SQL 错误或业务内容。

30 分钟后过期的分页读快照由循环每轮最多清理 500 条。财务事实、凭证、历史月报、预览和幂等身份不会被此清理删除，保证旧操作可查和重放。投影失败表可在受控数据库排障时关联 wallet，公开状态仅给数量和固定错误码。

## 尚未完成

完整非余额权益/订阅和可信汇率、支付与退款结算对账、完整收入成本利润闭环、正式政策采用/财务 cutover、生产负载及恢复演练、原生认证页面真实写入、最终联合前端构建与教程，以及同一正式 SHA 的 CI/安全/镜像验收仍需继续完成。此变更仅交给 Pixel 做运行控制联调，不能作为 Rio 上线指令。
