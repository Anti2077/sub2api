# 由配置声明图片和视频规格

本功能默认关闭。新增型号复用既有协议时，运营方在独立的标准 OpenAI 分组绑定一个 API Key 上游账号，配置准确的同名映射、模型白名单和独立倍率。报价、权限与供货能力须事先核实。以下名称、上游组和金额全是隔离测试数据，不代表生产报价，也不授权启用任何分组。

账号 extra 的 media_catalog 支持下列两种独立示例，每个账号只选一种。enabled 只在完成审核后开启。新目录存在时不回退到端点推断，不与旧 video_adapter 或 mono_variants 混用。配置错误、未知协议或停用时不供下单。原先没有新字段的账号沿用原策略。

```json
{
  "media_catalog": {
    "enabled": false,
    "protocol": "mono_v1",
    "media_type": "image",
    "variants": [
      {"id":"slot_A","model":"quartz7","group":"fixture","width":640,"height":512,"quality":"fine","ratio":"5:4","images":1,"formats":["png"],"unit":"image","purchase_fen":29,"retail_fen":47}
    ]
  }
}
```

```json
{
  "media_catalog": {
    "enabled": false,
    "protocol": "mono_v1",
    "media_type": "video",
    "variants": [
      {"id":"slot_B","model":"basalt8","group":"fixture","width":400,"height":320,"quality":"320p","ratio":"5:4","seconds":3,"images":1,"unit":"second","purchase_fen":37,"retail_fen":19}
    ]
  }
}
```

- purchase_fen 是每单含参考素材附加费的采购总分数。retail_fen 是每个计费单位的零售分数。image 和 request 每单一个单位，second 乘输出秒数。客户总额须大于采购总额。图片分组须启用按张计费并在对应尺寸档填入一致单价。分组独立倍率和充值倍率均为 1，附加手续费为零。已有目录中的产品继续核对冻结采购约束、原价限制和冲突报价。
- 同一账号的规格编号唯一，采购组一致，型号的单位一致，同一型号同一价格档的零售价一致。旧图片保留单型号专组限制。新图片目录可在同一分组列出多个型号，每个型号必须有显式白名单、同名映射和匹配的尺寸档价。规格明确输出像素、比例、质量或分辨率、素材数量和角色。视频时长限 1 到 60 秒。frames 要求两张图，按首帧、尾帧排列。其他参考素材按图、视频、音频顺序提交。reference_seconds 是服务端核对的参考视频总时长。图片输出可选静态 PNG、JPEG、WebP。
- mono_v1 复用已有的 HTTPS 提交、原单查询和 CNY 回执。只接受既有受限素材域和合规媒体。协议不同需新增适配器。账号必须与实际供货分组一致，配置本身不能证明上游已开通。提交前由服务端复核规格、权限和报价，图片使用 X-Image-Request-Id 与 X-Image-Expected-Cost，视频使用 Idempotency-Key 与 X-Video-Expected-Cost。金额为整单余额扣款，重试复用原标识。回执不符时禁止按成功扣款，状态不明须对账。
- 广场 models 和可绑分组 media_models 使用 media_type、unit、available、variants 展示。后者为空数组时不退回旧推断。登录目录和 Key 目录返回同源规格，price 为单位价，total_cost 为整单余额，total_cny 为整单人民币。逐笔、模型和每日用量读取结算时的 media_type、billing_mode、unit 与 actual_cost。逐笔兼容 media_unit。汇总含不同单位、缺失或未知快照时省略媒体字段，保留已结算的金额，按秒订单不重复乘时长。实际扣款为零时保留零，缺失时不得使用标准费用替代。视频另有 video_count、video_resolution、video_duration_seconds。订单保留提交时 unit。历史行无单位时不可按当前价反推。
- 迁移 273 只为保存了完整规格的任务放宽分辨率和比例格式。回退之前停提并核清在途任务，保留数据库和采购记录。不得对含新规格的表直接恢复旧约束。生产部署、正式上线及改价另行审批。
