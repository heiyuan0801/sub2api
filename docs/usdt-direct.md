# USDT 链上直充

用户打开充值中心的「USDT 链上直充」或访问 `/purchase?tab=usdt`，选择网络，扫描二维码或复制地址。二维码只包含地址，钱包端仍需核对网络及代币。每个账号有独立的收款地址。该账号的 EVM 网络共用一个地址，Solana 单独分配。固定地址收款和 TRC20 可使用 [BEpusdt 内置收款](bepusdt-local.md)。原有外部 BEpusdt 渠道继续独立下单和回调。

## 首次部署

直充和自动归集默认关闭。未设置 `SUB2API_USDT_CONFIG` 时，不启动链上服务。新版后端仍会执行数据库迁移，部署前备份 PostgreSQL。仅在一台同时处理用户请求和后台任务的 Sub2API 实例上启用，避免多个节点分别持有签名密钥。多机时需要把直充、结账信息和后台直充管理请求固定到该实例。

1. 离线准备两套不同的 BIP39 助记词，分别用于收款和支付网络手续费。独立备份并核验恢复能力。另生成随机 32 字节主密钥，以 64 个十六进制字符表示，长期保存。主密钥还用于生成内部订单兑换码和校验归集审批。不要使用 JWT 密钥、BEpusdt 密钥或日常钱包。
2. 在仓库及 Web 根目录之外放置两个 JSON 文件。由服务账号读取，权限设为 `0600`。以下是字段示意，不能直接用于收款。不要把真实内容发给客服、粘贴到后台、提交到 Git 或放入前端环境变量。
3. 将服务进程的 `SUB2API_USDT_CONFIG` 设为安装文件的绝对路径，重启应用。容器部署需挂载配置文件并使用容器内路径。初始化成功后，确认后台显示钱包已就绪，移除在线的初始化文件和安装配置中的 `bootstrap_file` 字段，保留离线备份。已有钱包不会被新助记词覆盖。
4. 打开「系统设置 → 支付设置 → USDT 链上直充」。先只开启一个已核对的网络，选择单笔限额并单独保存直充设置。支付总开关与余额充值必须同时允许，用户端才显示入口。检查节点状态和扫描区块高度。开放给用户前，在隔离环境完成小额充值、确认、重复查账和实际归集验收。

安装文件示例

```json
{
  "master_key": "<64 个随机十六进制字符>",
  "rpc": {
    "polygon": "https://polygon-node.example.invalid/<private-rpc-path>",
    "ethereum": "https://ethereum-node.example.invalid/<private-rpc-path>"
  },
  "bootstrap_file": "/run/secrets/usdt-bootstrap.json",
  "allow_auto_sweep": false
}
```

仅初始化时使用的文件

```json
{
  "deposit_mnemonic": "<独立的收款助记词>",
  "gas_mnemonic": "<独立的手续费钱包助记词>"
}
```

每条链只填对应主网的可信 HTTPS RPC，多个节点用英文逗号分隔。支持 `ethereum`、`polygon`、`bsc`、`arbitrum`、`solana`、`plasma` 和 `xlayer`。Plasma 和 X Layer 使用 USDT0。开通前核对 [代币合约、Mint 与精度](../backend/internal/cryptopay/service.go) 及钱包的提币网络。其他代币和原生币不计入余额。

## 入账和查账

- 默认单笔 1 到 10,000 USDT。按实际收到的金额先判断限额，再按 1 USDT 对应 1 美元余额向下截取到美分。例如到账 2.259999 USDT，订单和余额记 2.25 美元。原始金额及精度保存在订单快照。直充独立设置单笔限额，不经过普通收银台的每日限额、充值倍率、手续费或下单赠金计算。
- 后台扫链与用户 TxID 查账共用入账流程。确认数不足时等待，核对收款地址、合约、交易及确认数后，通过现有余额订单发放。同一网络、交易哈希和日志序号共用订单。用户查账仅处理本账号地址，不能填写入账金额。直充订单不走匿名查单或原路退款。
- 用户页每 15 秒刷新最近 30 条记录。后台直充设置可查看最近 10 条充值和归集记录。订单管理可选「USDT 链上直充」。超出限额或等待人工核对时，先核实转账与订单状态，避免重复发放。
- 支付总开关和余额充值开关控制用户入口。为处理在途转账，链上扫描与自动归集由直充设置单独控制。关闭入口后，先确认在途交易和已签名归集任务处理完毕，再停用直充或移除网络。旧地址仍可收到转账，停扫后不会自动处理。

## 自动归集

在安装文件中设置 `allow_auto_sweep` 为 `true`，并按网络设置 `sweep_evm` 和/或 `sweep_solana` 为自行核验的归集目标地址。重启后，在后台核对所选网络、归集目标和 Gas 钱包，设置总门槛并勾选确认。修改归集目标需重新批准。请区分归集目标与支付手续费的钱包，按需为后者准备网络原生币。

每小时检查归集，默认总门槛 1,000 USDT。各 EVM 网络的单地址门槛为 3 USDT，Solana 为 1 USDT。归集会产生链上费用。关闭自动归集不会撤回已经广播的转账。未启用到账即预付 Gas、零确认入账、共享收款地址或前端密钥导出。

## 接口与回退

| 方法 | 路径 | 访问范围 |
| --- | --- | --- |
| POST | `/api/v1/payment/usdt/address` | 当前用户的收款地址 |
| GET | `/api/v1/payment/usdt/history` | 当前用户的充值记录与生效网络 |
| POST | `/api/v1/payment/usdt/verify` | 当前用户提交 `chain` 与 `tx_hash` |
| GET / PUT | `/api/v1/admin/payment/usdt` | 管理员登录会话，保存时校验 `revision` |

数据库迁移为 `backend/migrations/284a` 至 `284n`。已有钱包或资金记录时，停用任务后仅回退应用，保留数据库表、主密钥和离线备份。只有从未使用的空库可以在停机时使用 [回滚脚本](../backend/migrations/rollback/284_usdt_direct.sql)。

链上引擎、内部 URL 校验及相关迁移改编自 [kiss-kedaya/sub2api 的 cryptopay](https://github.com/kiss-kedaya/sub2api/tree/5f0ed4660d9d8d6b782d32ddc1a99a7a4ea0d44d/backend/internal/cryptopay)，遵循仓库的 [LGPL-3.0 许可](../LICENSE)。本项目增加 USDT 白名单、美元精度、订单适配和归集审批校验。用户页、后台页面及接口使用本项目现有权限和支付流程。
