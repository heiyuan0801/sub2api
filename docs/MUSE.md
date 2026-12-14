# Muse 接入与视频按秒计费

## 管理员配置

1. 在「分组管理」创建 Muse 分组。需要生成媒体时，勾选「允许生成图片和视频」。
2. 在「视频生成计费」填写每秒单价（美元）。留空会阻止创建新视频，填 `0` 会允许免费生成。表单同步显示每秒实付和 5 秒示例。开启「视频倍率独立」后，分组倍率和用户专属倍率不再参与视频计费。
3. 在「账号管理」添加 Muse API Key 账号，绑定上面的分组。填入 Muse2API 的 Base URL，例如 `https://muse.example.com/v1`，以及上游的 `MUSE2API_KEY`。三个模型共用此配置。地址受当前网关出站策略限制，公网建议使用 HTTPS。
4. 在 Sub2API 给用户创建该分组的 API 密钥。客户端使用 Sub2API 的 `/v1` 地址和该密钥。请勿向客户端分发上游密钥。
5. 文本模型按现有分组或渠道的模型定价配置。图片沿用图片计费设置。视频单价保存在现有分组字段 `video_model_prices` 中，例如 `{"muse-video":{"default":0.02}}`。此处的 `0.02` 仅为示例。

## 接口

| 模型 | 接口 | 请求方式 |
| --- | --- | --- |
| `muse-spark` | `POST /v1/chat/completions`、`POST /v1/responses` | 使用 OpenAI 格式。Chat 支持 `stream: true`。上游不支持函数调用。 |
| `muse-image` | `POST /v1/images/generations` | JSON 请求包含 `prompt`、`size`，可以使用 `response_format: "url"` 或 `"b64_json"`。需要编辑图片时，在同一接口传入上游支持的参考图字段。 |
| `muse-video` | `POST /v1/videos`、`GET /v1/videos/{id}` | 创建任务后使用返回的 `id` 轮询。支持文本提示词，也可以在 JSON 中传入参考图。 |

媒体请求可以省略 `model`，网关根据路径选择对应的 Muse 模型。`size` 中的 `16:9` 或 `1:1` 表示画幅，视频单价不随画幅变化。仅转发生成和查询接口，不代理 Muse2API 的管理接口。

## 提交与查询

先将 Sub2API 的根地址放入 `SUB2API_URL`（不含 `/v1`），将分组密钥放入 `SUB2API_KEY`。以下命令会发起实际生成。

```bash
curl -sS "$SUB2API_URL/v1/videos" \
  -H "Authorization: Bearer $SUB2API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"muse-video","prompt":"一只小猫在草地上走动","duration":5,"size":"16:9"}'
```

用返回的任务 ID 替换 `task_xxx`，使用原分组和同一把密钥查询。建议间隔 5 秒。只需提交一次创建请求。

```bash
curl -sS "$SUB2API_URL/v1/videos/task_xxx" \
  -H "Authorization: Bearer $SUB2API_KEY"
```

- `queued` 或运行中时继续轮询。`failed` 表示失败，不计视频费用。
- 上游可能返回 `succeeded` 和 `result.url`，也可能返回 `completed` 和 `video.url` 或顶层 `url`。网关在首次查到成功状态且链接有效时结算，统一返回 `succeeded` 和完整的 `result.url`。上游媒体地址会暴露给接收者，请确保媒体域名对客户端可达，并妥善保管链接。
- 结算暂不可用时，网关返回带 `Retry-After` 的 HTTP 503。请重试查询，避免再次提交生成任务。
- 任务绑定和计费快照存于 Redis，默认有效期为 24 小时。请在有效期内轮询到终态。没有成功轮询的任务不会由后台自动结算。

## 费用计算

视频费用 = 创建任务时的每秒单价 × 计费秒数 × 结算时的有效倍率。

时长依次取成功结果中的 `result.duration`、`video.duration`、顶层 `duration`、创建任务时的 `duration`。上游 `elapsed` 为处理耗时，不参与计费。请求时长为正整数秒，省略时默认 5 秒。例如每秒 $0.02、成片 5 秒、倍率 0.5，费用为 $0.05。重复查询同一任务不会重复收费。

## 使用记录

用户和管理员在「使用记录」中都能看到成片时长、实际分辨率、计费时长、每秒原价、实付金额和耗时。视频按异步任务展示，传输层的请求类型仍记录首次成功查询的 HTTP 请求。

- 成片时长和分辨率来自成功响应或 MP4 头部。若上游未给出完整信息，首次结算时仅对同源的公开 `/v1/media/*.mp4` 做限量读取。最多两段，每段 64 KiB，共用 3 秒超时。请求不带密钥，不跟随重定向。
- 生成耗时来自上游 `elapsed`。总耗时是从提交到网关首次确认完成的时间，包含排队和等待轮询。计费时长继续使用计费快照与上游计费字段，读取视频信息不会改变扣费。
- 缺失的实测项显示「未记录」。历史日志只展示已有字段。数据库迁移 `276_usage_log_video_metadata.sql` 新增可空的 `usage_logs.video_metadata`，只保存宽、高和两个时长。回退应用后可保留该字段，也可使用 `backend/migrations/rollback/276_usage_log_video_metadata.sql` 移除它并清除相应的实测信息。
