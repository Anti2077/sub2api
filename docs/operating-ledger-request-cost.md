# 整笔请求供应商成本（开发契约，未完成正式核算）

迁移263扩展供应商成本证据到所有已保存的 `settle` / `image_capture` 请求，包括订阅和权益完全抵扣、客户扣款为零的请求。`usage_logs.actual_cost`、客户收费和模型标价均不作为采购成本。没有凭证仍为 `null`，只有明确的零成本凭证才是已知0。

## 接口与权限

- `GET /api/v1/admin/operating-ledger/request-facts?target_type=wallet&target_id=<用户ID>`：`ledger:read`。每条含 `billing_fact_id`、`cost_version`、`supplier_cost`、`supplier_cost_origin`、`request_cost_evidence_id`。金额及ID、版本均为字符串；`actual_cost`与`supplier_cost`同值，`cost_status`区分known/unknown；`recognized_revenue`仍为null，成本已知不代表收入或完整利润已核。
- `POST /api/v1/admin/operating-ledger/request-cost-evidence/preview`、`POST /request-cost-evidence`：`ledger:evidence`。预览与提交沿用现有操作身份、10分钟预览、版本、幂等、查单及审计。
- `GET /request-cost-evidence?target_type=billing-fact&target_id=<ID>`：全部不可变修订。
- `GET /request-cost-journal?target_type=billing-fact&target_id=<ID>`：明确反冲与替代，不移动现金。
- 查单 `GET /operations/<idempotency_key>?operation=request-cost-evidence` 仍按实际调用者隔离。
- capabilities：`request_cost_evidence`按写权限裁剪，`request_cost_reporting`按读权限裁剪。

预览示例（所有ID和凭证都是占位，不是真实供应商证明）：

```json
{
  "target_id": "123",
  "procurement_id": "00000000-0000-4000-8000-000000000001",
  "kind": "known",
  "amount": "0.6000000000",
  "currency": "CNY",
  "external_ref": "供应商账单/请求扣款凭证身份",
  "reason": "核对该整笔请求的供应商实际消费",
  "expected_versions": {
    "billing-fact:123": "1",
    "procurement:00000000-0000-4000-8000-000000000001": "1"
  }
}
```

提交：`{"preview_token":"<返回的UUID>","idempotency_key":"<唯一操作身份>"}`。丢响应先查单；同键同正文返回原结果，异正文409。版本错误409，预算不足或重复成本依据422，校验失败不落账。

## 预算、互斥及更正

1. 一笔请求可选“整笔供应商成本”或“完整钱包分摊成本”。二者同时已知会重复扣成本，因此API及数据库都拒绝共存（显式零也算已知）。切换前先把原依据追加更正为 `kind:unknown`，不覆盖或删除原记录。
2. `unknown`必须省略amount/currency，仍指定原采购及最新版本。它撤销当前断言而非确认零。
3. 新旧成本均占用同一个采购净实付预算；供应商退款不能挤占已分配给请求或钱包分摊的成本。采购现金只记最初付款/实际退款，追加/改价成本不再记现金，预付款不当期费用。
4. 跨采购更正额外指定 `previous_procurement_id`，`expected_versions`必须包括请求、旧采购、新采购。事务内反冲旧成本、释放旧预算、占用新预算。同采购/跨采购旧版本均不能静默通过。
5. 单笔请求锁与采购版本锁阻止并发写入重复成本或超预算。请求级修订及反冲凭证不可变。
6. 纯钱包请求仅在金额精确匹配全部钱包分摊、每条都有成本时，从已有钱包成本推导整笔成本。混有订阅或权益时，钱包部分不能代表整笔供应商成本，必须有整笔凭证。

## 报表边界

月报同一数据库快照新增 `request_costs`：保存请求总数、已知/未知成本请求数及已知部分金额。整笔与钱包成本去重后汇总。零条已知凭证时金额 `null`；即便全部已捕获请求都有凭证，也不自动声明完整企业成本、完整利润或财务cutover。未被捕获的请求、历史来源、订阅收入对价、支付退款和正式政策仍需对账。旧月报版本原样读取。

凭证是管理员对供应商消费的声明；系统检查身份、互斥和预算，不冒充供应商独立验证。本增量未改变真实余额、用户收费、订阅用量或权益扣费规则。
