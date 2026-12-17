# 画布 Agent 文本结果取回 v1

仅供单实例隔离验证。默认关闭。当前不应部署或在多实例上共享该目录。启动时会将本数据库中仍在运行的旧记录转入待核对状态，因此不能让另一台正在服务的实例共用这套表。

## 兼容普通画布文本

能力对象新增 `canvas_text_version = 1`。保留原有 `assistant-` 协议与权限。正式客户端的普通文本任务使用 `canvas-v1-` 加 64 位小写十六进制摘要，普通文字使用 `source` 类型。摘要由客户端按来源、稳定的子任务身份和最终请求体计算，服务端独立校验短期票据中的正文摘要、路径、用户、令牌、装置授权和有效期。此命名空间必须携带与票据完全匹配的 `Idempotency-Key`，丢失任一头均拒绝执行。查询和控制再次检查资源归属。授权设计参考 [OWASP ASVS 5.0.0 V8](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x17-V8-Authorization.md)。

所有文本回执共用原有存储、清理、并发和容量限制。无新增数据库表和计费类型。普通 API Key、自定义供应商、媒体生成和任意其他工具不会因升级加入回执。旧客户端忽略新增能力。新客户端连接旧站时保持原有本地恢复。范围扩展需同步验证桥接头传递、正文容量、实际授权名单及常态并发，不自动为其他设备开通。

使用 `TestCanvasTextAuthorization` 检查错误名称、身份与丢失请求头。使用 `TestTransferDatabaseAndHTTPContract` 中的 `testCanvasTextLifecycle` 验证从签发到模拟流式推理、重复请求、读回、ACK 和再次重放。测试中的费用为模拟标记，不能代替真实账单核对。

## 配置与协议

- `OOPII_AGENT_STORE` 为主站专用临时目录的绝对路径。只用于此实例。禁止放在日志、备份、共享下载或静态文件目录。启动会回收该命名空间中无数据库引用的孤立密文。
- `OOPII_AGENT_STORE_KEY` 为随机的 32 字节密钥，以 64 位十六进制表示。重启前后必须一致。旧结果没有清理完之前不要切换密钥。
- `OOPII_AGENT_DEVICE_HASHES` 为隔离安装名单，逗号分隔。对独立桌面安装的 64 字符随机十六进制凭据 `OOPII_AGENT_INSTALLATION` 的原始字符串做 SHA-256。不要在安装包嵌入通用凭据。正式发放、轮换与吊销尚需独立验收。
- 受信任主站 `GET /v1/transfer/capabilities` 返回 `agent_text_recovery` 的 version、available、max_bytes、ttl_seconds。专用接口要求原 API 凭据及 X-Canvas-Installation。查询、确认和取消允许原额度耗尽后的有效凭据，仍校验用户、令牌、设备和资源归属。
- `POST /v1/transfer/agent/authorize` 使用 id、digest、kind 和 path 签发有效期 60 秒的票据。digest 是最终请求体字节的 SHA-256。仅对流式 Responses 或 Chat 文本。普通文字为 source，control 仅允许 assistant_control。Astra 的 audio_view 和 video_view 按下节单独验证。
- 只有生成请求可经桥接。转发时保留原始路径、请求体、X-Canvas-Receipt 和 Idempotency-Key。后者为 canvas-a1- 加原请求编号。安装凭据永不经过桥接。关闭 POST 重试、缓存和流式缓冲。不得把票据、正文或安装凭据写进日志。若丢失票据但保留专用编号，服务端拒绝执行。查询、确认、取消始终直达主站。
- `GET /v1/transfer/agent/{id}` 只查已有请求。`POST /v1/transfer/agent/{id}/ack` 在本地持久化成功后调用，正文立即停止对外提供。`POST /v1/transfer/agent/{id}/cancel` 取消已找到的在线执行。主动停止后客户端同时禁止自动续推。
- 专用编号按用户唯一，先登记后选路预扣。409 只查原请求，不再走通用回执或切线重发。running 继续查询。unknown 和 unavailable 由客户端按 30 秒策略决定是否用新编号续推。expired 须手动继续。denied、rejected、cancelled 不允许自动续费。状态查询不能触发模型调用。
- 结果使用 AES-GCM 加密，单条明文序列化上限 1 MiB。完成后 24 小时过期，每 5 分钟清理一次。仅保留执行和计费关联，refund_requested 表示已申请退款。磁盘低于 20 GiB 或已用及在途预留达到 2 GiB 的 90% 时不发新票据。70% 告警。断开后延长最多 120 秒，单用户同时 2 个、单进程 10 个。进程重启不会替旧请求再次调用上游。

## 画布媒体读取

能力字段 `agent_text_recovery.canvas_media_version = 1`。`canvas-v1-` 的媒体轮次限定为流式 `/v1/responses` 和 `gpt-6.3-astra`。票据 kind 对应唯一严格的 `video_view` 或 `audio_view` 函数，禁用并行调用。每轮独立身份沿用同一套安装授权、原文摘要、执行唯一登记、预扣、结算与查询。服务端不会执行工具。

只允许在完整终态后保存文本或一个已校验的读取指令。校验调用标识、状态、函数、JSON 参数、时间区间与字段白名单。忽略推理内容、工具输出、帧和输入媒体。限制为加密前单条 1 MiB。客户端已落盘的 ACK 可能早于结算，因此运行中也可以登记提前到期，终态不得重置这次确认。原请求身份与账务仍保留。

## 验证

运行 controller 的 TestAgent 系列与 TestTransferDatabaseAndHTTPContract。使用独立的 SQLite、MySQL 和 PostgreSQL 测试库。测试会建表及删测试表。BenchmarkAgentStreamCapture 测量单帧解析内存。设置前核对目录、测试数据库和代理路由。生产前仍需验证安装凭据生命周期、集群租约与清理互斥、主站数据库容量、异常退款闭环、实际代理链路和原厂账单。

### 画布 GPT 软选路与观测

能力接口在启用会话选路时返回 `canvas_soft_cache_version=1`。保留 `oopii-v1-{agent|source|script|shots|text}-<40位小写十六进制>` 输入缓存标识。对 GPT 的 Responses 和 Chat Completions，在默认 Codex 规则之前识别。此标识只影响路由偏好，不能作为身份凭证、模型授权或结果查询依据。以已认证主体、令牌、接口、分组和型号隔离，优先使用上一次成功的渠道，TTL 为 900 秒。依旧遵守管理员渠道约束、单轮尝试范围、冷却和请求可安全重试的判定。全局关闭时不落入严格规则。普通 Codex 请求保持原策略。桥接丢弃可选会话头时，主站从签名正文中的缓存标识派生相同的 Session-Id，不修改正文。

管理员渠道亲和统计返回 `canvas` 数组，按模型、实际渠道和画布用途汇总请求、命中、输入、缓存 token 及告警。按进程统计，首次观测起每 24 小时滚动重置，进程重启清零。连续五次同范围、同渠道且输入至少 4096 token 的未命中触发一次警告，命中或间隔超过十分钟后重新累计。最多 512 个汇总桶、8192 个连续计数，不额外存储请求正文。消费记录保留 `admin_info.channel_affinity.canvas_kind`。核算费用用实际账单的 quota，不能把总费用差直接归因为缓存收益。上线顺序为中转站先行，验证能力声明、502 切换和成功后的新绑定，再更新客户端。

长输入达到 8192 token 且有命中、复用不足四分之一时计入 low_coverage_hits。部分命中不会触发换路。另有最多 8192 条进程内连续未命中记录，按完整隔离键分组。对内存内不超过 1 MiB 的请求，比对 input 或 messages 前 16 KiB 与指令、工具及格式的组合摘要，只做相似性判断。十分钟内同一渠道同前缀连续五次长输入零命中，下一条相同前缀的新请求可以尝试同组、同优先级、同权重、同类型且符合过滤条件的其他渠道。仅限 prefer 模式并允许成功更新绑定。每个范围十分钟内只尝试一次，保持强制绑定、自动切换保护和已配置的故障重试。选中时附加 canvas_cache_cold_peer 标记。不会主动提交探测请求，也不把缓存未命中视为服务失败。
