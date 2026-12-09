# Sub2API VLESS + REALITY 适配器

通过 **Sub2API → 同一网络空间的认证 SOCKS 入口 → sing-box → VLESS + REALITY/TCP → 节点出口** 接入。
客户端固定为 **sing-box 1.14.2**，支持 `xtls-rprx-vision` 和显式空 flow。
该适配器提供标准 URI 的严格导入、固定出口映射和可选部署配置；后台 UI 仍使用现有 SOCKS5 类型，不能直接粘贴 `vless://`。
不自研加密协议，不更改应用镜像、数据库结构、账号绑定、全局代理或现有轮换。

## 节点契约

每条线路提供：字面 IP `address`（IPv4/IPv6）、`port`、`uuid`、`network/type=tcp`、`security=reality`、
`encryption=none`（VLESS 本身不加密，外层 REALITY 必须启用）、`sni`、`pbk`（32 字节 X25519 公钥的无填充 base64url）、
`sid`（1–8 字节十六进制）、`fp=chrome`、`flow=xtls-rprx-vision` 或空。
仅支持 TCP 原始传输；WS、gRPC、多路复用、UDP、insecure、未知或重复参数均拒绝，不能静默丢弃参数。
节点端必须能解析业务目标域名；客户端不解析业务域名，节点 IP 也无需本地 DNS 引导。
本工具不验证出口国家、流量额度或节点运营方身份，这些由 Zephyr 实测并交付 Rio。

以下仅为文档测试地址、公钥和 UUID，不是真实线路：

```json
{
  "nodes": [{
    "name": "us-1",
    "listen_port": 18101,
    "username": "local-us-1",
    "password": "REPLACE_WITH_RANDOM_32_BYTE_URLSAFE_SECRET",
    "uri": "vless://bf000d23-0752-40b4-affe-68f7707a9661@192.0.2.1:443?type=tcp&security=reality&encryption=none&sni=example.com&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=0123456789abcdef&fp=chrome&flow=xtls-rprx-vision"
  }]
}
```

按此结构提供四条独立线路，建议监听 `18101`–`18104`。每个入口只路由到对应的单一节点；无直连或其他出口兜底。
本地密码使用安全随机生成的 24–128 位 URL-safe 字符，各入口单独生成。
URI、UUID、本地密码及生成的映射文件仅经安全文件交付，不贴到聊天、命令参数或 CI 日志。

## 生成与校验

Python 3.10+，无额外 Python 依赖。输入为当前用户所有、权限 `0600` 的普通文件；拒绝符号链接。
输出必须是不存在的新目录，会以 `0700` 创建，内部两文件 `0600`。失败只输出固定提示，不回显输入。

```sh
python3 tools/vless-reality/render.py --input /secure/nodes.json --output-dir /secure/vless-generation-1
sing-box check -c /secure/vless-generation-1/config.json
```

`config.json` 给 sing-box；`sub2api-proxies.json` 是给 Rio 的安全字段映射，**不是现有后台批量导入文件格式**。
创建代理时对应填写名称、SOCKS5、127.0.0.1、端口及本地用户名密码，设置 `fallback_mode=none`，禁止过期直连/旧远程代理兜底。
先建新代理并用测试账号验收，暂不改变现有账号绑定或六小时轮换。

## 可选容器部署（由 Rio/Zephyr 在授权环境执行）

将 `deploy/docker-compose.vless-reality.yml` 加在实际生产 Compose 配置及现有 override 后面。
`VLESS_REALITY_CONFIG` 为安全配置的绝对路径，`VLESS_REALITY_IMAGE` 必须为已核验版本为 1.14.2 的 sing-box 镜像 **不可变 digest**。
配置未绑定实际节点前，不提供假装可部署的镜像 digest。
侧车与 `sub2api` 共享网络空间，仅监听 `127.0.0.1`，不映射公网端口；不使用 host 网络、不添加特权。
绑定的配置文件必须事先存在，拒绝自动创建目录。
启动前在同一镜像中运行 `sing-box check`；只创建新适配器服务，不重建数据库或 Redis，不改应用配置。
应用容器重建会改变网络空间，**必须同时重新创建适配器**，否则入口不可用；不可因此回退直连。
配置更新用新安全目录，保留前一代文件并重建适配器，不原地修改正在使用的配置。
仅进程运行不能证明隧道健康；须从 Sub2API 的网络空间走每个认证入口实测 HTTPS、出口和业务。

## 验收与回滚边界

本地测试使用两个临时 REALITY 服务端、随机身份和自签测试目标证书，不访问生产。
覆盖：参数拒绝、权限与脱敏、真实握手、远程目标 DNS、HTTPS 非流式/SSE、并发入口隔离、错误公钥/UUID/本地认证、
节点不可达、TLS 握手 10 秒上限、服务端重启后同一客户端恢复，失败时目标没有收到请求。
这些是传输测试，不等于 Sub2API 的真实客户多轮、WebSocket、取消或生产轮换验收。

Zephyr 待交付：四条独立美国出口、不限流量且无人为限速、上述字段的安全配置、各入口身份与出口映射、真实握手/DNS/连通证据。
Rio 待验收：固定版本与镜像、四出口及现有容量约定、流式/非流式/多轮/WS/取消、并发不串出口、故障无直连、应用重启后的侧车恢复。
旧 SOCKS5 与账号绑定保留；生产切换、停止旧服务和改变轮换均由 Rio 按原授权流程执行。
回滚需显式把测试/切换账号恢复到已保存的原代理绑定，确认后停止新适配器；不删除旧节点或数据库记录。
加密保护应用到节点的链路，不保证出口信誉或绕过上游风控；本地代理入口仍需容器及主机访问控制。

## 开发验证

```sh
python3 -m unittest discover -s tools/vless-reality -p 'test_*.py' -v
SING_BOX_BINARY=/path/to/verified/sing-box python3 -m unittest discover -s tools/vless-reality -p 'test_*.py' -v
```

未设置 `SING_BOX_BINARY` 时互通测试明确跳过，不能写成互通已通过。
官方 Linux amd64 1.14.2 tar.gz 的 SHA256：`a684484d7477d1437282ee411f4d131d0340aaad60a7868841ebd5d87dd8a0c6`。
来源：[官方固定版本发布](https://github.com/SagerNet/sing-box/releases/tag/v1.14.2)、[VLESS 配置](https://github.com/SagerNet/sing-box/blob/v1.14.2/docs/configuration/outbound/vless.md)、[TLS/REALITY 配置](https://github.com/SagerNet/sing-box/blob/v1.14.2/docs/configuration/shared/tls.md)。
