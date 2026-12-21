# 订阅核算纵向增量：实际期间、人民币结算、退款和财务期初

本轮按用户“按照你觉得好的来就好了”选择政策 `subscription_elapsed_deferred_first_v1`。只扩展已捕获订阅的核算，不执行退款、不调整订阅、不修改余额或原有扣费。沿用钱包影子 FIFO；财务顶层 `complete=false`、amount/currency 仍 null，不能据已知小计声称完整经营账目。

## 政策

- 必须同时有 migration264 不可变实授起止、对应原币收款快照和独立人民币结算凭证。原币金额/币种、订单和钱包身份必须匹配。缺证保持未知。不得套用采购汇率。
- 凭证登记 gross CNY 和手续费，净到款=gross−fee；gross作为该订阅总对价。每个实际授予期间按已履约微秒直线分摊，累计端点取10位精度后相减，使相邻期间守恒。截至报表数据库事务时间，不提前确认未来期间。
- 部分退款的原币净累计不超过原收款；按累计原币占比确定原始账面人民币，末笔守恒；actual cash CNY−book CNY 为汇兑损失，可为负。费用单列。退款先冲未赚取递延，再在退款生效期冲已确认收入。冲销恢复剩余期间，已到期则在冲销期恢复收入，不改旧报告。
- 同一订阅的退款按生效时间追加，不允许倒插更早的退款；错误凭证通过追加冲销处理。所有实际结算/退款时间不能晚于提交时数据库时间。退款冲销代表整笔银行退款及手续费取消；仅部分金额或仅费用纠错尚无专用命令。
- 每个订单只接受一次独立结算；当前不提供该结算的修正/撤回命令，错单应暂缓登记。外部凭证号唯一；不向原手工现金表写第二笔收款。

## 已注册 HTTP

路径前缀 `/api/v1/admin/operating-ledger`。读取需 `ledger:read`；以下新写命令需独立 `ledger:finance`。全部 no-store，沿用真实预览、版本、幂等、事务审计及结果查回流程。

- POST `/subscription-settlements/preview` → POST `/subscription-settlements`：target_id=已捕获订阅订单；original_amount/original_currency、amount=实际gross CNY、currency=CNY、fee_cny、paid_at、external_ref、reason。结算新建不需要 expected_versions；每订单唯一。
- POST `/subscription-refunds/preview` → POST `/subscription-refunds`：target_id=结算 UUID、original_amount=本次原币退款、amount=实际人民币扣回、fee_cny、currency=CNY、effective_at、external_ref、reason；expected_versions[`subscription-settlement:UUID`]。
- POST `/subscription-refund-reversals/preview` → POST `/subscription-refund-reversals`：target_id=原退款 UUID、effective_at、external_ref、reason；expected_versions[`subscription-refund:UUID`]。不能冲销冲销行。
- GET `/subscription-settlements`（可用 target_type=order&target_id=订单）；GET `/subscription-refunds`（可用 target_type=settlement&target_id=UUID）。返回50行不可变分页快照。退款列表金额为正数幅值，reversal_of决定冲销方向；月报明细已签名。
- POST `/financial-cutover/preview` → POST `/financial-cutover`：kind=initialize，opening_available_credit/opening_frozen_credit（8位）、opening_deferred_cny（订阅递延，人民币分）、external_ref、reason、expected_versions[`financial-cutover:1`]。生效时间由成功事务生成，不接受回填日期。
- GET `/financial-cutover` 回读实际期初和证据标识。迁移默认不启用。

## 月报新合同

旧快照仍只读原JSON，不填当前字段。新月报同事务 financial 增加：

- policy_version 追加 `+subscription_elapsed_deferred_first_v1`。
- subscription_revenue：已捕获订阅收入单独的 FinancialMetric；coverage.unit=`captured_subscription_receipts`。
- subscription_cash：gross_in/refund_out/fees/fx_loss 为独立 Money；仅对应已登记订阅，不加到原现金总额、不冒充全站现金。complete=false。
- recognized_revenue.known_subtotal=旧钱包已知请求收入+订阅已履约净收入。
- gross_profit/operating_profit 继续净已知输入，整笔成本只扣一次；经营费用增加结算手续费、退款手续费和汇差；负汇差为收益。financial-entries继续同version/metric分页，利润成本费用已反号。
- 混合收入/利润 coverage.unit 改为 `captured_requests_and_subscription_receipts`，不是纯请求数；费用 `recorded_expense_and_settlement_entries`。前端必须按 unit 标注，不再固定写“捕获请求”或将订阅当请求成本配对。
- cutover.status 可 active，effective_at真实提交点，opening_reconciled=true；这只是已核期初边界，complete仍false。新待核 reason：subscription_grant_or_cny_settlement_missing、report_includes_pre_cutover_history、wallet_refund_and_benefit_policies_not_reconciled。未知原码应保留可读提示。

## 财务切换门槛

2秒数据库锁超时；锁定用户、钱包投影、来源及新财务写表后，核对声明总可用/冻结余额、投影余额逐钱包相等、无待处理/失败投影、剩余钱包来源已知、所有已捕获订阅有实授及人民币结算、处理器active。订阅递延声明按银行家舍入到分与实时计算一致，库中保留10位实际期初。未知历史不补零。外部声明是操作者核对，不是自动审计证明。期初前历史显式排除；月报跨过切换点时仍提示历史未核对。

## 实际余项

钱包支付部分退款的原币/结算/收入冲回没有因本订阅增量而完成；权益收入、所有历史成本费用、全站完整覆盖和净利润税费仍未完成。无原生页面E2E，未push/CI/镜像/生产部署。WS已有 df266e4 真101→1013/1008拒绝复现；跨平台正文/工具/续接适配未完成。文件夹289固定镜像不重复构建。
