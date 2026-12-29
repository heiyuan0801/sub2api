# System One 工单分流验收

## 新工单处理顺序

在后台「AI 助手设置」中配置兼容 OpenAI 的聊天接口并启用自动回复。网页提交前会告知用户数据用途，提交时自动带上后台已启用的功能，无需逐项勾选。系统会再次校验配置。如果只开启「智能分流」，System One 仅负责分类，由客服回复。旧客户端继续按 `use_ai` 和 `use_routing` 两个字段处理，不补发历史工单。

| 条件 | 分流结果 | 已启用 AI 回复时的处理方式 |
| --- | --- | --- |
| 未开启分流 | 无 | 沿用按请求 ID 或近 24 小时摘要排查的流程 |
| 用户明确要求人工，或客服接管 | 取消待分流，保留已完成的标签 | 停止自动回复，后续追问保持人工处理 |
| 账务，分数 ≥ 0.80 | billing | AI 根据脱敏对话先回答。退款、争议扣费和账户变更等需要实际操作的问题提示模型在答复后转人工 |
| 技术，分数 ≥ 0.80 | engineering | AI 可使用该客户的用量与报错摘要。诊断失败保留技术标签 |
| 低分、无分、越界、未知类别、超时或无效响应 | failed（未分类） | AI 仅根据脱敏对话回答或追问，不重试分类 |
| 聊天接口不可用、回复无效或超过自动回复限额 | 保留已有标签 | 保持开放，等待客服接手 |
| 人工已回复、工单已关闭、消息已更新 | 丢弃过期结果 | 已发出的网络请求无法撤回。按最新状态决定是否仍需处理 |

同一工单的追问沿用原分类。System One 使用独立密钥，只接收脱敏标题与第一条消息文字，最多 2,500 个 Unicode 字符。分流超时上限为 10 秒，更短的调用方期限优先。80% 是初始业务阈值，尚未做模型校准。聊天模型不接收附件，仅上传图片时会提示模型请用户补充文字。设置页的 HTTP 500 测试展示模型原始预测，不写入工单。

## 模拟测试

[测试集](../backend/internal/service/testdata/support_ticket_routing.json) 每种语言 10 条。测试将模拟的 choice 和 confidence 注入 HTTP 响应，独立断言最终决策 want。它验证代码行为，无法衡量线上模型的语义准确率。人工请求不发起分类。

| 案例 | 数量 | 验收重点 |
| --- | ---: | --- |
| zh-b / en-b | 6 | 充值未到账、重复扣费、发票、退款及 502 后争议扣费 |
| zh-e / en-e | 6 | 模型 502、充值后首 Token 变慢、401、429、断流、夹带分类指令的登录故障 |
| zh-u / en-u | 4 | 0.7999、0、缺失和 null 均拒绝自动分流。两类明确样本覆盖 0.80 和 1 |
| zh-h / en-h | 4 | 中英文标题或正文提出人工请求 |

额外测试覆盖父上下文到期、取消后迟到的成功响应、用户和客服接管、分流与聊天各自的超时、租约、重复追问、开放状态、消息数量及后台筛选。检查出站内容是否包含后续消息、用量、报错、请求标识、密钥、Cookie、邮箱、链接、IPv4、常见订单号、电话号码、卡号与验证码。正则无法识别所有自由文本中的个人信息，提交工单前仍应提醒用户不要附带敏感信息。

## 复现

从 backend 目录运行。集成测试需要独立的空 PostgreSQL 测试库，库名必须是 sub2api_ticket_ai_test。测试会应用迁移并写入模拟数据。未设置 DSN 时会跳过，请核对输出中出现 PASS。

```sh
go test -tags=unit -count=1 -run '^TestSupportTicket' ./internal/service ./internal/handler ./internal/server/routes ./internal/server/middleware
SUB2API_TICKET_AI_TEST_DSN="$TEST_DATABASE_URL" go test -tags=integration -count=1 -v -run '^TestSupportTicketAIPostgres$' ./internal/service
```

从 frontend 目录使用仓库指定的 pnpm 9 运行。

```sh
pnpm exec vitest run src/views/user/__tests__/TicketsView.spec.ts src/views/admin/__tests__/AdminTicketsView.spec.ts src/api/__tests__/supportTickets.spec.ts src/i18n/__tests__/localeKeyCompleteness.spec.ts
```

## 后续评估与 Codex 开发提示词

> 为现有工单分流增加独立、默认离线的评估命令。输入人工标注的合成中英文工单和独立预测文件，按案例 ID 对齐，禁止使用样本中的模拟预测冒充实测。用独立留出集比较 0.70、0.80、0.90 阈值。分语言输出账务与技术混淆矩阵、自动分流覆盖率、已分流准确率、账务错入技术的数量、人工接管漏检率、超时率和 P95 延迟。拒判单独统计，缺少预测或分母为零时标注无数据。增加聚合原因计数，区分低分、缺分、超时和格式错误。禁止记录工单正文、用户标识、密钥或上游原文，禁止读取生产工单。为重复 ID、非法分数、取消、敏感字段与空样本补充自动化测试。仅在独立验证后建议更改阈值。
