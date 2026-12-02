# 架构总览

> **读者**：工程师、架构评审
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 系统上下文

```mermaid
flowchart LR
  U[使用者] --> S[本系统]
  S --> X[外部系统]
```

- **账单服务**以 Flask HTTP API 作为对外边界，提供 `GET /api/invoices`，调用方可按 `status` 筛选发票；未指定状态时只返回 `issued` 状态的发票。
- **调用方**向账单服务提交订单标识、客户、金额、币种等账单信息，并查询发票列表；当前片段未展示其他外部参与者。
- **关系型数据库**是账单服务的持久化依赖。服务通过 SQLAlchemy 引擎连接 `BILLING_DATABASE_URL` 指定的数据源，并将发票写入 `invoices` 表。
- **第三方支付服务**是账单服务的外部依赖。服务通过环境变量 `STRIPE_KEY` 读取支付服务凭据，业务职责包括对账第三方支付流水。
- 配置由环境变量加载：`BILLING_DATABASE_URL` 为必需配置，`STRIPE_KEY` 可为空，`BILLING_CURRENCY` 未配置时默认使用人民币 `CNY`。
- 在所示边界内，依赖方向为调用方 → 账单服务 → 关系型数据库与第三方支付服务；未发现由数据库或支付服务反向调用账单服务的入口。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 容器/组件视图

模块事实来自 import 关系推导，是最可信的结构信息：

| 模块 | 文件 | 行数 | 语言 | 依赖的其他模块 |
|---|---:|---:|---|---|
| `services/billing` | 3 | 149 | Python | — |
| `services/order` | 3 | 171 | Go | shared |
| `(root)` | 2 | 43 | Dotenv/Markdown | — |
| `db` | 2 | 23 | SQL | — |
| `shared` | 2 | 57 | Go | — |
| `web` | 2 | 75 | JSON/TypeScript | — |
| `tests` | 1 | 24 | Python | — |

```mermaid
flowchart TD
  services_billing["services/billing<br/>3 files"]
  services_order["services/order<br/>3 files"]
  root["(root)<br/>2 files"]
  db["db<br/>2 files"]
  shared["shared<br/>2 files"]
  web["web<br/>2 files"]
  tests["tests<br/>1 files"]
  services_order --> shared
```

## 核心模块深读

### `services/billing`

- 规模：3 文件 / 149 行。
- 外部依赖：flask、psycopg2-binary、requests、sqlalchemy。
- 职责边界：账单服务负责将订单汇总为发票，并对接第三方支付网关；HTTP 接口只暴露发票查询与开具，不承担订单创建或支付流水落库职责。
- 系统上下文：账单服务通过 HTTP 接收调用方请求，使用 `BILLING_DATABASE_URL` 访问数据库，并在开具发票时通知支付网关，形成“调用方—账单服务—数据库／支付网关”的边界。
- 容器边界：Flask 应用是 HTTP 入口容器，SQLAlchemy 负责连接关系型数据库，`Invoice` 持久化模型与数据库形成账单状态存储；支付网关位于服务外部。
- 组件划分：
 - `Invoice` 映射 `invoices` 表，保存订单、客户、金额、币种、状态和创建时间。
 - `list_invoices` 负责按状态查询，默认范围为 `issued`。
 - `issue_invoice` 负责校验草稿状态、切换为 `issued` 并触发网关通知。
 - `notify_gateway` 是发票开具流程通往支付网关的调用边界。
- 依赖方向为 HTTP 路由 → SQLAlchemy ORM → 数据库；开具流程再由路由 → 支付网关通知边界单向流出。数据库模型不被网关组件反向依赖，当前片段未出现模块内循环依赖。
- `Invoice` 是模块内的数据核心：查询接口直接读取该模型，开具接口也以该模型的状态迁移作为业务一致性的依据。
- 金额使用 `Numeric(14, 0)` 并以 `amount_cents` 命名，以整数分存储，避免金额计算中的浮点精度问题。
- 发票开具采用显式状态机：仅 `draft` 可以转为 `issued`，其他状态返回 HTTP 409，防止同一发票被重复开具。
- 状态变更先提交数据库，再调用 `notify_gateway`，因此数据库状态与外部通知不是同一事务；网关通知失败时，已提交状态不会随当前请求回滚。
- 配置加载集中在应用初始化阶段：`BILLING_DATABASE_URL` 为必需环境变量，`STRIPE_KEY` 可选，`BILLING_CURRENCY` 未配置时默认为 `CNY`。
- 错误处理位于路由边界：业务状态冲突直接返回 JSON 错误和 HTTP 409；数据库会话通过 `try/finally` 保证关闭。
- 认证与日志未在当前入口中表现为独立中间件、装饰器或适配器；当前可确认的横切机制主要是入口级配置读取、路由内业务错误响应和数据库会话生命周期管理。

<!-- src: services/billing/app.py:1-60 sha:010414b4 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

### `services/order`

- 规模：3 文件 / 171 行
- 外部依赖：`github.com/google/uuid`、`github.com/lib/pq`；`github.com/gorilla/mux` 为间接依赖
- 内部依赖：`shared`
- C4 系统上下文：`services/order` 以独立的 Go 模块承载订单能力，模块路径为 `example.com/order`，对外通过订单数据结构表达订单标识、客户、金额和状态。
- C4 容器：该容器以 `Order` 作为订单领域模型，金额字段使用 `int64` 表示，并以分为单位序列化为 `amount_cents`；数据库字段使用 `id`、`customer`、`amount_cents`、`status`。`web` 侧存在同构的 `Order` 接口，字段类型为字符串和数字。
- C4 组件：订单模型、订单标识生成、数据库访问分别对应 `github.com/google/uuid`、`github.com/lib/pq` 这两个外部依赖；当前证据未显示认证、日志、错误处理或配置加载组件位于 `services/order` 内。
- 模块切分依据：将订单相关模型与数据库访问能力集中在 `services/order`，共享能力下沉至 `shared`；该边界使 `shared` 保持独立 Go 模块，不反向声明对 `services/order` 的依赖。
- 依赖方向：`services/order` 依赖 `shared`，即 `services/order → shared`；在所示模块声明中没有发现 `shared → services/order` 的反向依赖，因此未形成依赖环。
- 被依赖的核心：`shared` 是当前可见依赖关系中的公共基础模块，`services/order` 是其消费者；现有证据未显示其他模块对 `services/order` 的依赖。
- 技术选型：订单标识采用 UUID，金额采用分为单位的 `int64`，避免在模型层使用浮点数表达金额；PostgreSQL 驱动使用 `github.com/lib/pq`。`github.com/gorilla/mux` 在当前模块中标记为间接依赖，模块直接使用的主要外部库为 UUID 和 PostgreSQL 驱动。
- 横切关注点：认证、日志、错误处理和配置加载的具体归属在当前代码证据中没有可定位的实现，不能据此判断它们位于 `services/order` 还是 `shared`；已确认的模块边界仅包括订单模型、UUID、数据库访问以及 `shared` 依赖。

<!-- src: services/order/go.mod:1-10 sha:79dbfc3d anchor:"module example.com/order" -->
<!-- src: shared/go.mod:1-4 sha:492e8853 anchor:"module example.com/shared" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

### `(root)`

- 规模：2 文件 / 43 行
- 模块边界：`services/billing` 以账单与发票为核心业务边界，模块说明覆盖“订单汇总成发票”和“对账第三方支付流水”两项职责；当前片段展示了发票列表 HTTP 接口、发票持久化模型、数据库会话以及运行时配置读取。
- 依赖方向：当前可确认的依赖均由账单模块指向基础设施与外部能力，包括 Flask HTTP 层、SQLAlchemy 数据库层、环境变量配置，以及导入的 `requests` HTTP 客户端。片段未展示其他业务模块对账单模块的调用，也未展示账单模块调用其他业务模块，因此不能据此形成全局模块依赖图或判断是否存在环。
- 核心对象：`Invoice` 是该模块已展示的核心领域模型，字段覆盖订单、客户、金额、币种、状态和创建时间；金额使用整数分与 `Numeric(14, 0)`，避免使用浮点数表示货币金额；`order_id` 建立索引，为按订单关联查询提供数据库侧入口。
- 技术选型：Web 接口采用 Flask，并通过 `/api/invoices` 暴露按状态过滤的发票列表，默认状态为 `issued`。 持久化采用 SQLAlchemy 声明式模型与独立 Session，数据库地址通过 `BILLING_DATABASE_URL` 注入。 结算币种通过 `BILLING_CURRENCY` 配置，默认值为 `CNY`；`STRIPE_KEY` 通过环境变量读取，缺失时使用空字符串。
- 横切关注点：配置在模块导入阶段集中读取数据库地址、支付服务密钥和结算币种，业务逻辑不直接读取进程环境。 当前片段未展示认证、日志和统一错误处理机制。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

### `db`

- 规模：2 文件 / 23 行
- 边界：`db` 模块以迁移脚本作为入口，职责限定在数据库结构演进这一件事上，不承载业务读写逻辑。模块内可见的改动是一次针对 `orders` 表的增量结构调整。
- 为什么这样切：把 schema 变更从业务代码里剥离出来，让每次结构演进都以一条可单独审阅、可按序执行的脚本落地；业务侧得到的是表结构本身提供的区分能力，而不是散落在各处的字段判断。
- 兼容性选择（ADR）：新增列取 `VARCHAR(32) NOT NULL DEFAULT 'pending'`，旧数据由数据库自动补齐，因此不需要额外的回填脚本。代价是默认值语义被固化进表定义——若将来默认值需要改变，只能通过新的迁移语句表达，而不能回头改写既有脚本。
- 依赖方向：`db` 是被依赖的一侧，业务侧通过表结构而非模块内部实现来获得订单状态这一能力；模块自身不依赖其他模块的结构约定。
- 代价：状态取值目前只由迁移脚本中的注释与默认值约定（待支付 / 已支付 / 已取消，`pending` 为默认值），缺少集中的约束点，取值集合的收敛要等后续迁移来承担。

<!-- src: db/migrations/001_add_order_status.sql:1-4 sha:95a450d3 anchor:"-- 增加订单状态字段，用于区分待支付/已支付/已取消。" -->

### `shared`

- 规模：2 文件 / 57 行
- 模块边界：`shared` 以 `example.com/shared` 作为独立 Go module，对外提供共享代码能力；模块内部通过 Go module 路径进行标识和引用
- 技术选型：使用 Go Modules 管理模块边界，模块声明使用 Go 1.21 版本

<!-- src: shared/go.mod:1-4 sha:492e8853 anchor:"module example.com/shared" -->

## 模块间依赖明细

以下是 `scan` 从 import 语句解析出的真实依赖边，不是猜测：

- `services/order` 依赖 `shared`

<!-- src: services/order/go.mod:1-3 sha:9461d8f5 anchor:"module example.com/order" -->

## 决策记录（ADR）

| 日期 | 决策 | 备选方案 | 理由 | 后果 |
|---|---|---|---|---|
## 横切关注点

| 关注点 | 实现位置 | 说明 |
|---|---|---|
| 配置加载 | `web/src/api.ts` | 通过 `process.env` 读取 `API_BASE`、`NODE_ENV`、`WEB_PORT`；分别用于订单服务地址、监听行为和端口配置，均提供本地默认值 |
| 认证鉴权 | `web/src/api.ts` | 当前 Web 入口未实现认证或鉴权中间件，订单接口直接处理请求 |
| 日志/追踪 | `web/src/api.ts` | 服务启动时使用 `console.log` 输出监听端口；当前模块未实现请求追踪或结构化日志 |
| 错误处理 | `web/src/api.ts` | 下单参数不合法时返回 HTTP 422；调用订单服务失败时抛出 `Error`，并将下游状态码写入错误消息 |

<!-- src: web/src/api.ts:1-2 sha:3350185f anchor:"import express from 'express';" -->

<!-- src: web/src/api.ts:1-56 sha:ea0aac65 anchor:"import express from 'express';" -->
