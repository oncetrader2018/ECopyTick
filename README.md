# ECopyTick

基于 Web 的 **MT5 交易复制系统**（PRD v1.0）。核心服务 **ECopyAPI** 解耦 Master EA 与 Slave EA，实现**多主多从、实时同步、可审计**的跟单能力。

技术栈：Go / Gin / Redis / PostgreSQL / SSE / REST / JWT / Vue3。

---

## 架构

```
Master EA ──POST /api/v1/signals──▶ ECopyAPI (Go)
                                        │
                                        ├─ JWT 鉴权 / 校验 / signal_id 幂等去重
                                        ├─ 持久化（memory / Redis / PostgreSQL）
                                        └─ 实时分发（SSE / 长轮询）
                                              │
                              Slave EA ◀──────┤ GET /api/v1/stream | /signals/poll
                                       │      │
                                       ├──────┘ POST /api/v1/ticket-mappings （开仓后上报 master↔slave 映射）
                                       │
                                       └─ POST /api/v1/executions （执行回报 ACK）
```

**数据流要点**
- Master 用「快照比对」自动生成 7 类信号，EA 启动即建立基线，不把已有持仓误当成新信号。
- Slave 定时长轮询 `/signals/poll`（默认每 1 秒），按游标 `since` 增量拉取，断点续传。
- 每笔开仓/挂单成功后，Slave 把 `master_ticket → slave_ticket` 上报到服务端的 `ticket_mappings`（按 `slave_id` 隔离），重启时再拉回——**多 Slave 互不影响，可迁移恢复**。映射同时落盘到本机 `MQL5/Files/ecopytick_slave_state.csv` 作为兜底。

---

## 目录结构

```
ECopyTick/
├─ cmd/server/main.go          # 服务入口（加载配置、初始化存储、优雅关闭）
├─ internal/
│  ├─ config/                  # 配置（YAML + 环境变量）
│  ├─ model/                   # 数据模型（Signal / Execution / TicketMapping / 账号 / 复制关系 ...）
│  ├─ store/                   # 存储接口 + memory / redis / postgres 实现
│  ├─ auth/                    # JWT 签发与校验
│  ├─ service/                 # 业务逻辑：实时 fan-out、幂等、长轮询
│  ├─ handler/                 # HTTP 处理函数
│  ├─ metrics/                 # Prometheus 指标
│  ├─ router/                  # 路由与中间件
│  └─ ui/                      # 内嵌 Web 控制台（Go embed 构建产物 dist/）
├─ web/                        # Vue 3 + Vite + Element Plus 控制台源码
├─ ea/
│  ├─ ECopyTick_Lib.mqh        # MQL5 共享库（JSON、WebRequest 封装）
│  ├─ ECopyTick_Master.mq5     # Master EA
│  └─ ECopyTick_Slave.mq5      # Slave EA
├─ config.yaml.example         # 配置示例
├─ Dockerfile / docker-compose.yml
└─ README.md
```
![img.png](img.png)
---

## 信号类型（Master 快照比对自动产出）

| 检测到 | 发布事件 | Slave 动作 |
| --- | --- | --- |
| 新增持仓 | `OPEN` | 按复制规则市价开仓（BUY/SELL） |
| 持仓消失（全平/反手/锁仓中的平仓部分） | `CLOSE` | 平掉映射到的本地持仓 |
| 持仓手数减少 | `PARTIAL_CLOSE` | 平掉指定手数（减仓） |
| 持仓 SL/TP 变化（含追踪止损/保本/取消） | `MODIFY` | 改本地持仓 SL/TP |
| 新增挂单 | `PENDING_OPEN` | 放置 6 种挂单 |
| 挂单消失 | `PENDING_CANCEL` | 删除本地挂单 |
| 挂单价格/SL/TP 变化 | `PENDING_MODIFY` | 改本地挂单触发价/SL/TP |

> 组合挂单（`BUY_STOP_LIMIT` / `SELL_STOP_LIMIT`）在 Slave 端**降级为普通 STOP**（信号仅带一个价格）。

---

## 快速开始（PostgreSQL 后端）

默认配置 `config.yaml.example` 即为 PostgreSQL 后端，首次启动**自动建库建表**，无需手工建库。

```bash
# 1) 编译（含内嵌前端，需先构建 web）
cd web && npm install && npm run build && cd ..
go build -o ecopytick.exe ./cmd/server

# 2) 启动
./ecopytick.exe -config config.yaml.example
# 或仅用环境变量：ECOPY_STORE=postgres ./ecopytick.exe
```

服务监听 `:8080`，Web 控制台 `http://localhost:8080`，指标 `/metrics`，健康检查 `/healthz`。

> 临时用内存后端（零依赖）：`ECOPY_STORE=memory ./ecopytick.exe`

### ⚠️ 本地开发关键：必须用 PostgreSQL 后端

**`ECOPY_STORE` 默认是 `memory`**。内存后端每个进程各自独立，**EA 写进 A 进程的数据，web 连到 B 进程（或默认内存）会查不到**。所以本地务必显式指定 PostgreSQL：

```bash
# DSN 默认值已指向云库 114.67.222.57:5432/ecopytick，因此只设下面这一行即可
ECOPY_STORE=postgres ./ecopytick.exe
# 或同时指定端口，使 EA / web / 后端三者一致（见下）
ECOPY_STORE=postgres ECOPY_HTTP_ADDR=:8088 ./ecopytick.exe
```

只要后端带 `ECOPY_STORE=postgres`，即使 EA 和 web 跑在不同端口的后端实例上，也会共享同一份 PG 数据，不会空。

### ⚠️ 端口 / 代理必须对齐（EA、后端、Web 三者同地址）

- EA（Master/Slave）的 `API_URL` 默认 `http://127.0.0.1:8088`；后端默认监听 `:8080`（docker 也是 8080）。
- **本地请确保三者指向同一 host:port**：要么后端 `ECOPY_HTTP_ADDR=:8088`，要么把 EA 的 `API_URL` 改成 `http://127.0.0.1:8080`。
- 用 `npm run dev` 看前端时，Vite 代理默认指向 `localhost:8088`；若后端在别的端口/远程，用环境变量覆盖：
  ```bash
  VITE_PROXY_TARGET=http://114.67.222.57:8080 npm run dev   # 然后开 http://localhost:5173
  ```
- 若用 Go 内嵌的 Web（开 `http://<后端地址>`），相对路径 API 自动对齐，无需代理。

### 获取 Token

推荐在 **Web 控制台对应账号页点击「生成 Token」** 直接复制 JWT 填入 EA（api_secret 不下发前端，无法自行换取）。
也可用配置文件里的种子账号走接口：

```bash
curl -X POST localhost:8080/api/v1/auth/token \
  -H "Content-Type: application/json" \
  -d '{"api_key":"mk_demo","api_secret":"mk_secret"}'   # Master
# {"api_key":"sk_demo","api_secret":"sk_secret"}        # Slave
# {"api_key":"admin","api_secret":"admin-secret"}        # Admin
```

### 发布信号（示例）

```bash
curl -X POST localhost:8080/api/v1/signals \
  -H "Authorization: Bearer <MASTER_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"signal_id":"sig-1","master_id":"account_A","event":"OPEN",
       "ticket":123456,"symbol":"XAUUSD","type":"BUY","volume":0.1,
       "price":2350.5,"sl":2340,"tp":2370}'
```

### Slave 订阅（长轮询 / SSE）

```bash
# 长轮询（Slave EA 实际使用的方式）
curl "localhost:8080/api/v1/signals/poll?topic=account_A&since=" \
  -H "Authorization: Bearer <SLAVE_TOKEN>"

# SSE 实时流（可选）
curl -N "localhost:8080/api/v1/stream?topics=account_A" \
  -H "Authorization: Bearer <SLAVE_TOKEN>"
```

### 执行回报（ACK）

```bash
curl -X POST localhost:8080/api/v1/executions \
  -H "Authorization: Bearer <SLAVE_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"signal_id":"sig-1","slave_id":"account_B","status":"FILLED",
       "slave_ticket":987654}'
```

### 持仓映射上报 / 拉取

```bash
# 开仓后由 Slave 自动上报（slave_id 取自身 Token，不可伪造）
curl -X POST localhost:8080/api/v1/ticket-mappings \
  -H "Authorization: Bearer <SLAVE_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"master_id":"account_A","master_ticket":123456,"slave_ticket":987654,"symbol":"XAUUSD"}'

# Slave 启动时拉回自己的映射
curl "localhost:8080/api/v1/ticket-mappings" -H "Authorization: Bearer <SLAVE_TOKEN>"
```

### 账号统计分析（Analytics）

按 Master / Slave 账号汇总盈亏（点数 = 价格差 ÷ 品种最小价位）：

- **单量**：成对的 OPEN+CLOSE 回合交易数
- **盈利点数**：正盈利点数之和（毛利）
- **止损点数**：负盈利绝对值之和（毛损）
- **纯盈利点数**：净利 = 盈利 − 止损

```bash
# Admin：查任意账号
curl "localhost:8080/api/v1/analytics?role=master&id=master-1d05b838" \
  -H "Authorization: Bearer <ADMIN_TOKEN>"
# {"role":"master","id":"master-1d05b838","trades":12,"profit_points":145.3,"loss_points":62.0,"net_points":83.3}

# Master / Slave 登录后：只能查自己，role/id 以 Token 身份为准（URL 参数可省略或被覆盖）
curl "localhost:8080/api/v1/analytics" -H "Authorization: Bearer <MASTER_TOKEN>"
```

> 仅统计**带 `point` 的新数据**：旧信号 / 旧回报没有点位信息（=0），会按 0 点数计入单量但不计盈亏点数。重编后的 EA 才会上报真实价格与最小价位。

---

## API 一览

| 方法 | 路径 | 角色 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/v1/auth/token` | 公开 | 换取 JWT |
| POST | `/api/v1/signals` | master | 发布信号 |
| GET | `/api/v1/signals` | admin, master | 查询信号流水（**master 仅看自己**；支持 master/ticket/type/status/时间区间/limit） |
| GET | `/api/v1/stream` | slave | SSE 实时流 |
| GET | `/api/v1/signals/poll` | slave | 长轮询（`topic` / `since` / `timeout`） |
| POST | `/api/v1/executions` | slave | 执行回报 ACK |
| GET | `/api/v1/executions` | admin, slave | 查询执行回报（**slave 仅看自己**） |
| POST | `/api/v1/ticket-mappings` | slave | 上报持仓映射 |
| GET | `/api/v1/ticket-mappings` | slave | 拉取自身映射 |
| GET/POST/DELETE | `/api/v1/masters` | 列表 GET 任意已登录角色；POST/DELETE/token 仅 admin | 主账号管理 |
| POST | `/api/v1/masters/:id/token` | admin | 生成 Master Token |
| GET/POST/DELETE | `/api/v1/slaves` | 列表 GET 任意已登录角色；POST/DELETE/token 仅 admin | 从账号管理 |
| POST | `/api/v1/slaves/:id/token` | admin | 生成 Slave Token |
| GET/POST/PUT/DELETE | `/api/v1/copy-relations` | admin | 复制关系（见下方说明） |
| GET | `/api/v1/analytics` | admin, master, slave | 账号统计分析（**非 admin 仅查本人**：单量 / 盈利点数 / 止损点数 / 纯盈利点数） |
| GET | `/api/v1/audits` | admin | 审计日志 |
| GET | `/healthz` | 公开 | 健康检查 |
| GET | `/metrics` | 公开（可配） | Prometheus 指标 |
| GET | `/ea/*` | 公开 | 下载 EA 文件（.ex5/.mq5/.mqh） |
| `/*` | SPA | 公开 | Web 控制台 |

> **关于 `/copy-relations`**：后端接口与数据库表保留，但**复制行为（手数模式、最大手数、品种映射、滑点等）实际由 Slave EA 的输入参数决定**，服务端该接口不参与 EA 执行逻辑。Web 控制台的「复制关系」页面已移除，相关配置请在 Slave EA 的 `输入参数` 中设置。

---

## 数据模型（关键字段）

**Signal**
`signal_id, master_id, event, ticket, symbol, type, volume, price, point, sl, tp, timestamp, magic, comment, status, seq, created_at`

- `point`：品种最小价位（`SymbolInfoDouble(SYMBOL_POINT)`），由 Master EA 在每条信号中上报，用于将价格差换算成「点数」。旧数据该列为 `0`（已迁移回填）。

**Execution（执行回报）**
`id, signal_id, slave_id, status, slave_ticket, price, point, error, created_at`

- `point`：执行成交时的品种最小价位，由 Slave EA 在 ACK 中上报。

**TicketMapping（持仓映射）**
`master_id, slave_id, master_ticket, slave_ticket, symbol, created_at` —— 主键 `(master_id, master_ticket, slave_id)`，多 Slave 各自隔离。

---

## MQL5 EA 使用

1. 将 `ea/` 下三个文件复制到 MT5 的 `MQL5/Experts/` 目录（`.mqh` 放同目录或 `Include/`）。
2. MT5 → 工具 → 选项 → EA交易 → 勾选「允许 WebRequest」，并把 **API 地址用 IP 形式**（如 `http://127.0.0.1:8080`）加入 URL 白名单。`localhost` 会被拒绝，EA 报 4014 无法连接。
3. **先在模拟账户全链路验证，再上实盘。**

> **点位上报**：Master EA 现在为每条信号附带 `point`（品种最小价位 `SYMBOL_POINT`），且 `CLOSE` 信号携带**真实平仓成交价**（按成交量加权）；Slave EA 的 ACK 也上报成交价与 `point`。后端据此把价格差换算成「点数」用于账号统计。旧版 EA（无 `point` 字段）发布的信号，统计时按 0 点数计入单量、不计盈亏点数——请重编并重载两个 EA 以获得完整统计。

### Master EA 输入参数

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `API_URL` | `http://127.0.0.1:8088` | ECopyAPI 地址（白名单须用 IP） |
| `MASTER_ID` | `master-1d05b838` | 本账号在系统中的 Master ID |
| `TOKEN` | — | JWT（Bearer），在 Web 控制台「生成 Token」获取 |
| `MAGIC_FILTER` | `0` | 0=复制全部订单；非 0=仅复制该 magic 的订单 |
| `COMMENT_TAG` | `ECopyTick` | 信号备注，便于排查 |

### Slave EA 输入参数

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `API_URL` | `http://127.0.0.1:8088` | ECopyAPI 地址（白名单须用 IP） |
| `SLAVE_ID` | `slave-da768801` | 本账号在系统中的 Slave ID |
| `TOKEN` | — | JWT（Bearer），须为 **Slave 类型** Token |
| `MASTER_IDS` | `master-1d05b838` | 订阅的 Master，逗号分隔可多个（**须与发布端 ID 一致**） |
| `COPY_MODE` | `ratio` | `ratio`=按比例 / `fixed`=固定手数 |
| `RATIO` | `1.0` | 比例模式：本仓手数 = Master 手数 × RATIO |
| `FIXED_LOT` | `0.1` | 固定模式每笔手数 |
| `MAX_LOT` | `5.0` | 单笔最大手数风控上限（0=不限制） |
| `SYMBOL_MAPPING` | `XAUUSD=GOLD` | 品种映射 `SRC=DST;SRC2=DST2`（**必须映射到 Slave 终端真实存在的品种名**） |
| `MAGIC` | `10001` | 本 EA 下单的魔术码 |
| `SLIPPAGE` | `30` | 允许滑点（点） |

> 手数计算：`ComputeVolume` 先按模式算基准，超过 `MAX_LOT` 截断，≤0 回退 `FIXED_LOT→0.01`，最后按**目标品种**的 `VOLUME_STEP`/`VOLUME_MIN` 归一化（保证经纪商可接受）。

---

## Web 控制台

内嵌 Vue 控制台随服务一同提供（根路径 `/`，与 API 共享端口）。**使用前需先构建前端**：

```bash
cd web && npm install && npm run build   # 产物输出到 ../internal/ui/dist，由 Go 嵌入
cd .. && go build -o ecopytick.exe ./cmd/server
```

页面：`概览`、`Master 账号`、`Slave 账号`、`信号流水`、`执行回报`、`账号统计`、`审计日志`、`EA 使用指南`。

> ⚠️ Web 控制台**没有「复制关系」页面**：复制行为（手数模式、最大手数、品种映射、滑点）全部由 **Slave EA 输入参数**决定；服务端 `/copy-relations` 接口仅作为后端 Admin 能力保留，不参与 EA 执行逻辑，也无对应 UI。

- **概览 / 信号流水**：展示 `master_id / event / ticket / symbol / type / volume / price / sl / tp / status / 时间(YYYY-MM-DD HH:MM:SS)`。SL/TP/价格为 0 时显示 `—`。
- **账号统计**：选择角色 + 填写账号 ID（Admin 可查任意账号；Master/Slave 登录后自动锁定为本账号），展示 **单量 / 盈利点数 / 止损点数 / 纯盈利点数**。
- **错误可见**：所有列表/统计页在 API 失败时会在顶部红字显示具体错误（如 `Failed to fetch`、`401`、`converting NULL to float64` 等），不再静默空表，便于排查。
- **执行回报**：每条信号的执行结果（FILLED / ERROR + 返回码），用于核对多步链路（如 开仓→设TP→设SL）。
- **Master / Slave 账号**：创建账号、生成 Token。
- 信号列表 `status` 字段含义：`PENDING`（已发布）/ `SENT` / `ACKED`（已回报）/ `FAILED` / `EXPIRED`。

---

## Docker 部署

```bash
docker compose up --build
```

仅启动 `api` 一个服务：复用你已有的**外部 PostgreSQL**（云库 `114.67.222.57:5432`，首次启动自动建表），不内置 postgres 容器；`store=postgres` 时不依赖 Redis，故也不启 redis。`ECOPY_STORE=postgres` 已在 `docker-compose.yml` 中设好。Web 由镜像**多阶段构建自动打包**（无需本地先 build web）。

```bash
docker compose up --build -d
# 镜像内已完成前端构建并嵌入，后端监听容器 8080，按 compose 映射到宿主机 8080
```

> **EA 地址必须与 docker 后端一致（否则仍查不到数据）**：docker 监听 `8080`（不是 EA 默认的 8088）。
> - 若 docker 跑在 VPS：`EA_API_URL = http://114.67.222.57:8080`，浏览器打开 `http://114.67.222.57:8080`，登录 `admin`/`admin-secret`。
> - 若 docker 跑在本机：`EA_API_URL = http://127.0.0.1:8080`，浏览器打开 `http://localhost:8080`。
> 两者都连同一云库 PG，数据互通。改完 EA 的 `API_URL` 后**重新编译并加载** EA。

---

## 运维注意事项（实战踩坑）

1. **Slave 必须订阅正确的 `MASTER_ID`**：Slave 只轮询自己填写的 Master ID 主题。若 ID 与发布端不一致，永远收不到信号（服务端正则返回 204，不报错）。
2. **`SYMBOL_MAPPING` 不能映射到不存在的品种**：若映射到 Slave 终端没有的品种（如把 `XAUUSD` 映射成 `GOLD` 但该账户黄金就叫 `XAUUSD`），`trade.Buy` 会报 `Invalid order type`（retcode 10035）。两边同名可**留空**。
3. **MT5 白名单只能用 IP**：`API_URL` 填 `localhost` 或域名会连接失败（4014）。
4. **`TOKEN` 须为 Slave 类型**：用 Master/Admin Token 会被 401/403 拒绝。
5. **信号时效性**：Slave 仅拉取其游标之后的新信号；建议 Slave 就绪后再让 Master 产生新交易来验证。EA 重启后由本地 `ecopytick_slave_state.csv` 续拉，不会重放历史信号重开仓。
6. **只挂一个 Slave 实例**：同一账户挂多个 Slave EA 会重复开仓。
7. **已知限制**：Master 端「净仓账户加仓（持仓手数增加）」目前不发信号；组合挂单降级为普通 STOP。
8. **本地默认是内存存储**：`ECOPY_STORE` 默认 `memory`，每个后端进程数据互不共享。本地开发必须 `ECOPY_STORE=postgres`（DSN 默认已指向云库，无需另行配置），否则 EA 写入 PG 的数据在本机 `go run` 起的默认内存后端里看不到 → 页面空。Docker 部署已在 `docker-compose.yml` 设好 `ECOPY_STORE=postgres`，不受影响。
9. **EA / 后端 / Web 端口必须一致**：EA `API_URL` 默认 `127.0.0.1:8088`，后端默认 `:8080`。本地要么后端 `ECOPY_HTTP_ADDR=:8088`，要么把 EA 改成 `8080`。`npm run dev` 的 Vite 代理默认 `localhost:8088`，可通过 `VITE_PROXY_TARGET` 覆盖；若 web 与 EA 打到不同后端实例且都连 PG，则仍共享数据（见第 8 条）。
10. **`point` 列为新增字段**：老库升级时自动 `ALTER TABLE ... ADD COLUMN point`，历史行 `point=NULL` 已在迁移中回填为 `0`；查询用 `COALESCE(point,0)` 兜底。只有当 EA 重编后（带价格/最小价位上报）产生的交易才有真实盈亏点数。

---

## 已实现能力（对照 PRD）

| 模块 | 状态 |
| --- | --- |
| 信号发布 / 订阅（SSE + 长轮询） | ✅ |
| 快照比对自动产出 7 类信号 | ✅ |
| JWT 鉴权 + 角色（master/slave/admin） | ✅ |
| 信号校验 + `signal_id` 幂等去重 | ✅ |
| 持久化：memory / Redis / PostgreSQL 三后端 | ✅ |
| 每 Slave 独立消费者（fan-out） | ✅ |
| 持仓映射 ticket-mappings（多 Slave 按 slave_id 隔离 + 本地落盘） | ✅ |
| 执行回报 ACK + 审计日志 | ✅ |
| 管理 API（账号 / 信号流水 / 执行回报；复制关系仅保留后端 Admin 接口） | ✅ |
| **账号统计分析**（单量 / 盈利点数 / 止损点数 / 纯盈利点数，按 Master/Slave 汇总） | ✅ |
| **EA 上报价格 + 品种最小价位（point）**，后端据此计算真实盈亏点数 | ✅ |
| **角色权限放开**：Master 看自己信号、Slave 看自己执行、任意登录角色看账号列表 | ✅ |
| Prometheus 指标 | ✅ |
| 内嵌 Web 控制台（Vue，含账号统计页；API 错误前端可见） | ✅ |
| MQL5 Master / Slave EA | ✅（MVP，已 MT5 实测调优） |

## 路线图（PRD §13）

- **MVP（v0.1）**：内存+文件持久化、单 Master→多 Slave、长轮询 —— 已可运行。
- **V1（v1.0）**：Redis + PostgreSQL、SSE、JWT、风控与审计、Admin API、内嵌 Web 控制台 —— 本次已实现。
- **V2（v2.0）**：多租户、K8s、Grafana、高级风控、Redis Pub/Sub 多实例分发。

## 安全提示

生产环境务必：使用 HTTPS、修改 `ECOPY_JWT_SECRET`、配置 API Key 轮换、开启 IP 白名单与速率限制，并遵守经纪商与当地法规。系统不承诺收益，不承担交易损失。
