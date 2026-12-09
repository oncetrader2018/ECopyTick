# ECopyTick 产品需求文档（PRD）

| 项目 | 内容 |
| --- | --- |
| 产品名称 | **ECopyTick** |
| 核心服务 | **ECopyAPI**（ECopyTick 核心 Web 服务） |
| 文档版本 | v1.0 |
| 文档状态 | 草案 |
| 创建日期 | 2026-10-12 |
| 目标平台 | MetaTrader 5（MT5） |
| 技术栈 | Go / Gin / Redis Streams / PostgreSQL / SSE / REST / JWT |
| 部署形态 | 自托管 / 云服务 / Docker / Kubernetes |

---

## 1. 背景与目标

### 1.1 背景

MT5 本身不提供跨账户、跨机器的原生交易复制能力。交易者、资金管理人、量化团队常需要将 **Master 账号 A** 的交易动作，实时复制到 **Slave 账号 B、C、D**。现有方案多依赖本地文件、DLL、第三方闭源软件，存在延迟高、不可审计、扩展性差、跨平台困难等问题。

ECopyTick 旨在构建一套 **基于 Web 的 MT5 交易复制系统**，通过中心化服务 ECopyAPI 解耦 Master EA 与 Slave EA，实现多主多从、实时同步、风控可配置、信号可审计。

### 1.2 产品目标

- **实时复制**：Master 账号开仓、平仓、修改止损止盈、部分平仓等动作，秒级同步到 Slave 账号。
- **多主多从**：支持一个 Master 复制到多个 Slave，也支持多个 Master 独立复制。
- **跨机器部署**：Master EA、Slave EA、ECopyAPI 可部署在不同 VPS。
- **可靠投递**：信号持久化、幂等消费、断线重连、失败重试。
- **风控可控**：手数比例、固定手数、最大手数、日亏损限制、品种映射、保证金检查。
- **可审计**：所有信号、执行结果、错误日志可查询。
- **易于接入**：Master EA 通过 REST 发布信号，Slave EA 通过 SSE 或长轮询消费信号。

### 1.3 非目标

- 不直接对接经纪商流动性、不管理客户资金。
- 不提供投资建议、不保证盈利。
- 不替代 MT5 终端本身。
- 不实现跨经纪商订单路由。

---

## 2. 术语定义

| 术语 | 说明 |
| --- | --- |
| Master EA | 部署在 Master 账号 A 上的 MQL5 EA，负责监控交易并发布信号。 |
| Slave EA | 部署在 Slave 账号 B、C 上的 MQL5 EA，负责消费信号并执行交易。 |
| ECopyAPI | ECopyTick 核心 Go Web 服务，提供发布、订阅、管理 API。 |
| Signal | 交易信号，描述一次开仓、平仓、修改等动作。 |
| Master Ticket | Master 账号中的订单/仓位 ticket。 |
| Slave Ticket | Slave 账号中复制生成的订单/仓位 ticket。 |
| 复制关系 | 定义 Master 到 Slave 的映射、手数规则、风控规则。 |
| SSE | Server-Sent Events，服务端到客户端单向实时推送。 |
| 长轮询 | Slave EA 通过 HTTP 请求等待新信号，适合 MQL5 WebRequest。 |

---

## 3. 总体架构

### 3.1 架构图
![img.png](img.png)

```mermaid
flowchart LR
  A[Master EA<br/>账号 A] -->|POST /api/v1/signals| API[ECopyAPI<br/>Go Web 服务]
  API --> Redis[(Redis Streams)]
  API --> PG[(PostgreSQL)]
  Redis --> API
  API -->|SSE / 长轮询| B[Slave EA<br/>账号 B]
  API -->|SSE / 长轮询| C[Slave EA<br/>账号 C]
  Admin[Admin 控制台] --> API
```

### 3.2 核心流程

1. Master EA 监控 A 账号交易事件。
2. Master EA 通过 REST API 将信号推送到 ECopyAPI。
3. ECopyAPI 进行 JWT 鉴权、信号校验、幂等检查。
4. 信号写入 Redis Streams，并持久化到 PostgreSQL。
5. Slave EA 通过 SSE 或长轮询订阅信号。
6. Slave EA 解析信号，执行品种映射、手数计算、风控检查。
7. Slave EA 调用 `OrderSend()` 执行交易。
8. Slave EA 回报执行结果给 ECopyAPI，形成审计记录。
9. Admin 控制台可查看复制关系、信号流水、执行状态、错误日志。

---

## 4. 角色与权限

| 角色 | 权限 |
| --- | --- |
| Master EA | 发布信号、心跳上报、查询自身状态。 |
| Slave EA | 订阅信号、ACK 执行结果、心跳上报。 |
| Admin | 管理账号、复制关系、风控规则、查看审计日志。 |
| 只读用户 | 查看信号、执行记录、统计报表。 |

鉴权方式：JWT + API Key。Master 与 Slave 使用不同角色 Token。

---

## 5. 功能需求

### 5.1 Master EA

| 编号 | 功能 | 优先级 | 说明 |
| --- | --- | --- | --- |
| M-01 | 交易事件捕获 | P0 | 监听 `OnTradeTransaction()`，捕获开仓、平仓、修改 SL/TP、部分平仓。 |
| M-02 | 信号构建 | P0 | 生成 JSON 信号，包含 ticket、symbol、type、volume、price、sl、tp、timestamp。 |
| M-03 | REST 发布 | P0 | 通过 `WebRequest()` POST 到 ECopyAPI。 |
| M-04 | 失败重试 | P0 | 指数退避重试，本地缓存未发送成功信号。 |
| M-05 | 心跳上报 | P1 | 定期上报 EA 状态、账号、品种、连接状态。 |
| M-06 | 幂等 ID | P0 | 每个信号生成唯一 `signal_id`，避免重复复制。 |
| M-07 | 白名单配置 | P0 | 用户需在 MT5 选项中将 ECopyAPI URL 加入 WebRequest 允许列表。 |

### 5.2 ECopyAPI

| 编号 | 功能 | 优先级 | 说明 |
| --- | --- | --- | --- |
| A-01 | 发布 API | P0 | `POST /api/v1/signals`，接收 Master EA 信号。 |
| A-02 | 订阅 API | P0 | `GET /api/v1/stream`（SSE）和 `GET /api/v1/signals/poll`（长轮询）。 |
| A-03 | JWT 鉴权 | P0 | Master、Slave、Admin 分角色鉴权。 |
| A-04 | 信号校验 | P0 | 校验必填字段、类型、时间戳、ticket 合法性。 |
| A-05 | 幂等去重 | P0 | 基于 `signal_id` 去重。 |
| A-06 | 消息持久化 | P0 | Redis Streams + PostgreSQL。 |
| A-07 | 广播分发 | P0 | 每个 Slave 独立消费者组，确保每个 Slave 收到全量信号。 |
| A-08 | ACK 机制 | P1 | Slave 执行后回传 ACK，记录执行状态。 |
| A-09 | 管理 API | P1 | 账号、复制关系、风控规则 CRUD。 |
| A-10 | 监控指标 | P1 | Prometheus 指标：信号数、延迟、失败数、在线 Slave 数。 |
| A-11 | 审计日志 | P1 | 所有信号与执行结果可查询。 |

### 5.3 Slave EA

| 编号 | 功能 | 优先级 | 说明 |
| --- | --- | --- | --- |
| S-01 | 订阅信号 | P0 | 优先长轮询，后续支持 SSE/Socket。 |
| S-02 | 信号解析 | P0 | 解析 JSON，识别事件类型。 |
| S-03 | 品种映射 | P0 | 支持 `XAUUSD` ↔ `GOLD` 等映射。 |
| S-04 | 手数计算 | P0 | 固定手数、比例手数、净值比例。 |
| S-05 | 风控检查 | P0 | 最大手数、最大回撤、日亏损、保证金检查。 |
| S-06 | 执行交易 | P0 | 调用 `OrderSend()` 开仓、平仓、修改。 |
| S-07 | Ticket 映射 | P0 | 维护 Master Ticket → Slave Ticket 映射。 |
| S-08 | 幂等消费 | P0 | 已处理 `signal_id` 不重复执行。 |
| S-09 | 断线重连 | P0 | 从上次 `signal_id` 继续拉取。 |
| S-10 | 执行回报 | P1 | 回传 ECopyAPI 执行结果。 |

### 5.4 Admin 控制台

| 编号 | 功能 | 优先级 | 说明 |
| --- | --- | --- | --- |
| C-01 | 账号管理 | P1 | 管理 Master/Slave 账号与 Token。 |
| C-02 | 复制关系 | P1 | 配置 A → B、A → C 的复制规则。 |
| C-03 | 风控配置 | P1 | 手数、品种、回撤、滑点等。 |
| C-04 | 信号流水 | P1 | 查询信号、执行状态、错误。 |
| C-05 | 监控面板 | P2 | 在线状态、延迟、盈亏统计。 |

---

## 6. API 设计

### 6.1 发布信号

```http
POST /api/v1/signals
Authorization: Bearer <master_token>
Content-Type: application/json
```

```json
{
  "signal_id": "550e8400-e29b-41d4-a716-446655440000",
  "master_id": "account_A",
  "event": "OPEN",
  "ticket": 123456,
  "symbol": "XAUUSD",
  "type": "BUY",
  "volume": 0.10,
  "price": 2350.50,
  "sl": 2340.00,
  "tp": 2370.00,
  "timestamp": 1710000000000,
  "magic": 10001,
  "comment": "ECopyTick"
}
```

### 6.2 订阅信号（SSE）

```http
GET /api/v1/stream?topics=account_A
Authorization: Bearer <slave_token>
Accept: text/event-stream
```

事件示例：

```text
event: trade
id: 550e8400-e29b-41d4-a716-446655440000
data: {"event":"OPEN","ticket":123456,"symbol":"XAUUSD","type":"BUY","volume":0.10}

```

### 6.3 长轮询

```http
GET /api/v1/signals/poll?since=550e8400-e29b-41d4-a716-446655440000&timeout=30
Authorization: Bearer <slave_token>
```

- `200`：返回新信号。
- `204`：无新信号。

### 6.4 ACK 执行结果

```http
POST /api/v1/executions
Authorization: Bearer <slave_token>
Content-Type: application/json
```

```json
{
  "signal_id": "550e8400-e29b-41d4-a716-446655440000",
  "slave_id": "account_B",
  "status": "FILLED",
  "slave_ticket": 987654,
  "price": 2350.80,
  "error": ""
}
```

### 6.5 管理 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/auth/token` | 获取 JWT |
| GET | `/api/v1/masters` | Master 列表 |
| GET | `/api/v1/slaves` | Slave 列表 |
| POST | `/api/v1/copy-relations` | 创建复制关系 |
| PUT | `/api/v1/copy-relations/{id}` | 更新风控规则 |
| GET | `/api/v1/signals` | 查询信号 |
| GET | `/api/v1/executions` | 查询执行结果 |

---

## 7. 数据模型

### 7.1 核心表

| 表名 | 说明 |
| --- | --- |
| `users` | 用户与角色 |
| `masters` | Master 账号 |
| `slaves` | Slave 账号 |
| `copy_relations` | 复制关系与风控配置 |
| `signals` | 交易信号流水 |
| `executions` | Slave 执行结果 |
| `ticket_mappings` | Master Ticket → Slave Ticket |
| `audit_logs` | 操作审计日志 |

### 7.2 信号状态

`PENDING` → `SENT` → `ACKED` / `FAILED` / `EXPIRED`

### 7.3 执行状态

`FILLED` / `PARTIAL` / `REJECTED` / `ERROR`

---

## 8. 非功能需求

| 类别 | 要求 |
| --- | --- |
| 延迟 | 同区域 P95 < 200ms；SSE 内部 P95 约 68ms。 |
| 吞吐 | 单实例支持 1000+ 信号/秒。 |
| 可用性 | 99.9%。 |
| 一致性 | 信号至少一次投递，Slave 幂等消费。 |
| 扩展性 | ECopyAPI 无状态，可水平扩展；Redis/PostgreSQL 可集群。 |
| 安全 | HTTPS、JWT、API Key、IP 白名单、速率限制。 |
| 可观测性 | Prometheus + Grafana + 结构化日志。 |
| 兼容性 | MT5 Windows / Linux Wine / macOS Docker。 |

---

## 9. 安全与合规

- 所有 API 必须使用 HTTPS。
- Master/Slave/Admin 使用不同 JWT 角色。
- 支持 API Key 轮换与吊销。
- 敏感配置加密存储。
- 用户需自行遵守经纪商与当地法规。
- 系统不承诺收益，不承担交易损失。

---

## 10. 部署架构

```mermaid
flowchart TB
  LB[负载均衡 / Nginx] --> API1[ECopyAPI 实例 1]
  LB --> API2[ECopyAPI 实例 2]
  API1 --> Redis[(Redis Cluster)]
  API2 --> Redis
  API1 --> PG[(PostgreSQL)]
  API2 --> PG
  Master[Master EA] --> LB
  SlaveB[Slave EA B] --> LB
  SlaveC[Slave EA C] --> LB
```

- 所有 MT5 终端建议部署在低延迟 VPS。
- ECopyAPI 使用 Docker 部署，生产环境使用 Kubernetes。
- Redis Streams 用于实时分发，PostgreSQL 用于持久化与审计。

---

## 11. 监控与告警

| 指标 | 说明 |
| --- | --- |
| `ecopytick_signals_total` | 信号总数 |
| `ecopytick_signal_latency_ms` | 信号端到端延迟 |
| `ecopytick_executions_failed` | 执行失败数 |
| `ecopytick_slaves_online` | 在线 Slave 数 |
| `ecopytick_redis_lag` | Redis 消费延迟 |

告警渠道：Telegram、Email、Webhook。

---

## 12. 风险与应对

| 风险 | 应对 |
| --- | --- |
| MT5 WebRequest 限制 | 引导用户添加 URL 白名单；提供长轮询。 |
| 网络延迟 | VPS 靠近经纪商；SSE/Socket 优化。 |
| 经纪商限制 EA | 提前确认经纪商政策。 |
| 账户模式不一致 | 强制检查 Hedging/Netting。 |
| 滑点与拒单 | 滑点控制、重试、部分成交处理。 |
| 信号重复 | `signal_id` 幂等。 |
| 资金回撤 | 风控规则、日亏损停止。 |

---

## 13. 路线图

### MVP（v0.1）

- Master EA REST 发布信号。
- ECopyAPI 发布 API + 长轮询订阅。
- Slave EA 接收并执行。
- 单 Master → 多 Slave。
- 内存 + 文件持久化。
- 模拟账户全链路测试。

### V1（v1.0）

- Redis Streams + PostgreSQL。
- SSE 订阅。
- JWT 鉴权。
- 品种映射、手数比例、基础风控。
- ACK 与审计日志。
- Admin 基础 API。

### V2（v2.0）

- Admin Web 控制台。
- 多主多从、多租户。
- Kubernetes 部署。
- Prometheus/Grafana 监控。
- Kafka 可选。
- 高级风控与报表。

---

## 14. 验收标准

1. Master 账号 A 开仓 0.1 手 XAUUSD，Slave 账号 B、C 在 1 秒内完成复制。
2. Master 平仓后，Slave 对应仓位同步平仓。
3. Master 修改 SL/TP，Slave 同步修改。
4. 断网重连后，Slave 不重复执行已处理信号。
5. 风控规则生效：超过最大手数或日亏损时拒绝复制。
6. 所有信号与执行结果可在 Admin 查询。
7. 模拟账户连续运行 72 小时无严重错误。

---

## 15. 附录

### 15.1 信号事件类型

| 事件 | 说明 |
| --- | --- |
| `OPEN` | 开仓 |
| `CLOSE` | 平仓 |
| `MODIFY` | 修改 SL/TP |
| `PARTIAL_CLOSE` | 部分平仓 |
| `PENDING_OPEN` | 挂单 |
| `PENDING_CANCEL` | 取消挂单 |

### 15.2 配置示例

```yaml
ecopytick:
  api_url: "https://api.ecopytick.com"
  master_id: "account_A"
  slave_id: "account_B"
  token: "jwt_token"
  copy_mode: "ratio"
  ratio: 1.0
  max_lot: 1.0
  symbol_mapping:
    XAUUSD: GOLD
```

---

**文档结束**

ECopyTick 的目标是成为一套可靠、可扩展、可审计的 MT5 交易复制基础设施。建议先以模拟账户完成 MVP，再逐步引入持久化、风控与监控，最终形成生产级复制交易平台。