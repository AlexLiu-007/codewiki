# 详细设计

> **读者**：接手实现的工程师
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 模块职责与对外符号

### `services/billing`

| 符号 | 种类 | 位置 | 文档注释 |
|---|---|---|---|
| `Invoice` | class | `services/billing/app.py:22-33` | 一张发票对应一个客户在一个账期内的应付总额。 |
| `list_invoices` | function | `services/billing/app.py:37-45` | 按状态过滤发票列表，默认只返回已开具的。 |
| `issue_invoice` | function | `services/billing/app.py:49-61` | 把草稿发票置为已开具，并通知支付网关。 |
| `notify_gateway` | function | `services/billing/app.py:64-73` | 调用支付网关登记待收款，失败不阻塞主流程。 |
| `serialize` | function | `services/billing/app.py:76-84` | — |
| `fetch_settlements` | function | `services/billing/reconcile.py:17-27` | 从支付网关拉取指定日期的结算流水。 |
| `reconcile_daily` | function | `services/billing/reconcile.py:30-57` | 对账入口：由 cron 每晚触发一次。 返回对账报告，包含已匹配、金额不符、网关缺失三类计数。 |

#### `Invoice`

- 种类：`class`，对外可见
- 签名：`class Invoice(Base):`
- 注释：一张发票对应一个客户在一个账期内的应付总额。

- 字段/成员：`id`、`order_id`、`customer`、`amount_cents`、`currency`、`status`、`created_at`
- 变更频度：该文件历史提交 1 次

<!-- src: services/billing/app.py:22-33 sha:1eed0369 anchor:"class Invoice(Base):" -->

#### `list_invoices`

- 种类：`function`，对外可见
- 签名：`def list_invoices():`
- 注释：按状态过滤发票列表，默认只返回已开具的。

- 内部调用：`serialize`
- 变更频度：该文件历史提交 1 次

<!-- src: services/billing/app.py:37-45 sha:c2b1fb17 anchor:"def list_invoices():" -->

#### `issue_invoice`

- 种类：`function`，对外可见
- 签名：`def issue_invoice(id):`
- 注释：把草稿发票置为已开具，并通知支付网关。

| 参数 | 类型 |
|---|---|
| `id` | `—` |

- 内部调用：`notify_gateway`、`serialize`
- 变更频度：该文件历史提交 1 次

<!-- src: services/billing/app.py:49-61 sha:8a29cc45 anchor:"def issue_invoice(id):" -->

#### `notify_gateway`

- 种类：`function`，对外可见
- 签名：`def notify_gateway(inv):`
- 注释：调用支付网关登记待收款，失败不阻塞主流程。

| 参数 | 类型 |
|---|---|
| `inv` | `—` |
- 变更频度：该文件历史提交 1 次

<!-- src: services/billing/app.py:64-73 sha:e2151ed8 anchor:"def notify_gateway(inv):" -->

### `services/order`

| 符号 | 种类 | 位置 | 文档注释 |
|---|---|---|---|
| `Order` | struct | `services/order/main.go:14-19` | Order 表示一笔客户订单。金额以分为单位存储，避免浮点误差。 |
| `Store` | interface | `services/order/main.go:22-26` | Store 是订单持久化的抽象，便于测试时替换为内存实现。 |
| `Open` | function | `services/order/store.go:16-26` | Open 建立连接池并校验可用性。 |
| `sqlStore.Create` | method | `services/order/store.go:29-38` | Create 写入一笔订单。状态默认置为 pending，由后续流程推进。 |
| `sqlStore.Get` | method | `services/order/store.go:41-47` | Get 按 ID 读取单笔订单，不存在时返回 sql.ErrNoRows。 |
| `sqlStore.List` | method | `services/order/store.go:50-65` | List 返回全部订单。生产环境应分页，此处为示例简化。 |

#### `Order`

- 种类：`struct`，对外可见
- 签名：`type Order struct`
- 注释：Order 表示一笔客户订单。金额以分为单位存储，避免浮点误差。

- 字段/成员：`ID string`、`Customer string`、`Amount int64`、`Status string`
- 变更频度：该文件历史提交 3 次

<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->

#### `Store`

- 种类：`interface`，对外可见
- 签名：`type Store interface`
- 注释：Store 是订单持久化的抽象，便于测试时替换为内存实现。

- 方法集：
  - `Create(o Order) error`
  - `Get(id string) (Order, error)`
  - `List() ([]Order, error)`
- 变更频度：该文件历史提交 3 次

<!-- src: services/order/main.go:22-26 sha:21159bb1 anchor:"type Store interface {" -->

#### `Open`

- 种类：`function`，对外可见
- 签名：`func Open(dsn string) (*sqlStore, error)`
- 注释：Open 建立连接池并校验可用性。

| 参数 | 类型 |
|---|---|
| `dsn` | `string` |

- 返回：`*sqlStore`、`error`

- 内部调用：`Open`
- 变更频度：该文件历史提交 1 次

<!-- src: services/order/store.go:16-26 sha:d6f33663 anchor:"func Open(dsn string) (*sqlStore, error) {" -->

#### `sqlStore.Create`

- 种类：`method`，对外可见
- 签名：`func (s *sqlStore) Create(o main.Order) error`
- 注释：Create 写入一笔订单。状态默认置为 pending，由后续流程推进。

| 参数 | 类型 |
|---|---|
| `o` | `main.Order` |

- 返回：`error`

- 内部调用：`orders`
- 变更频度：该文件历史提交 1 次

<!-- src: services/order/store.go:29-38 sha:f6c50d5d anchor:"func (s *sqlStore) Create(o main.Order) error {" -->

### `(root)`

- 模块职责：账单服务负责将订单汇总为发票，并与第三方支付流水进行对账。当前可见的 HTTP 接口只提供发票列表查询，没有展示发票生成或支付对账的写入流程。
- 对外 HTTP 接口：
 - `GET /api/invoices`：按 `status` 查询发票列表；未提供 `status` 参数时使用 `issued`。
 - `list_invoices` 从查询参数读取 `status`，默认值同样为 `issued`，随后创建数据库会话。
- 内部关键类型：
 - `Invoice` 映射 `invoices` 表；一条记录表示某客户在一个账期内的应付发票，包含 `id`、`order_id`、`customer`、`amount_cents`、`currency`、`status` 和 `created_at`。
 - `amount_cents` 使用 `Numeric(14, 0)`，不保存小数金额；`currency` 默认值为 `CNY`，`status` 默认值为 `draft`。
 - `Base` 是 SQLAlchemy 声明式模型基类；`engine` 绑定账单数据库；`Session` 是绑定到该引擎的会话工厂。
- 模块级配置：`BILLING_DATABASE_URL` 为必填环境变量，缺失时模块导入会触发 `KeyError`；`STRIPE_KEY` 为可选环境变量，缺失时取空字符串；`BILLING_CURRENCY` 为可选结算币种，默认 `CNY`。
- 数据流：`GET /api/invoices` 进入 `list_invoices`，读取 `status` 查询参数，创建 `Session` 后进入发票查询阶段。所给片段未展示后续查询、序列化以及是否存在写入或落库操作。
- 并发与事务：可见代码中没有显式锁、提交、回滚或幂等键逻辑；`Session` 的创建本身不构成已提交事务。
- 异常路径：查询参数 `status` 未做枚举或格式校验，调用方可传入任意字符串；数据库连接及查询异常的处理方式未在所给片段中体现。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

### `db`

- `db` 模块负责数据库结构迁移；当前入口为订单表增加状态字段 `orders.status`，用于区分待支付、已支付和已取消状态。
- 对外暴露的数据库符号为 `orders.status`。该字段类型为 `VARCHAR(32)`，约束为 `NOT NULL`，默认值为 `'pending'`。
- 执行迁移时，新增字段会通过默认值自动为旧数据赋予 `'pending'`，因此兼容已有订单数据，无需额外回填脚本。
- `db` 模块通过 SQL DDL 变更表结构，不涉及请求入口、业务函数或应用层内部类型。

<!-- src: db/migrations/001_add_order_status.sql:1-4 sha:95a450d3 anchor:"-- 增加订单状态字段，用于区分待支付/已支付/已取消。" -->

### `shared`

| 符号 | 种类 | 位置 | 文档注释 |
|---|---|---|---|
| `Cents` | type | `shared/money/money.go:11-11` | Cents 是一个以分为单位的金额。 |
| `Cents.Add` | method | `shared/money/money.go:14-19` | Add 返回两笔金额之和。 |
| `Cents.Valid` | method | `shared/money/money.go:22-24` | Valid 判断金额是否可用于下单。 |
| `Cents.String` | method | `shared/money/money.go:27-35` | String 以「元」的形式格式化，仅用于展示。 |

#### `Cents`

- 种类：`type`，对外可见
- 签名：`type Cents int64 // Add 返回两笔金额之和。 func (c Cents) Add(other Cents) (Cents, error)`
- 注释：Cents 是一个以分为单位的金额。
- 变更频度：该文件历史提交 1 次

<!-- src: shared/money/money.go:11-11 sha:d0aaf03a anchor:"type Cents int64" -->

#### `Cents.Add`

- 种类：`method`，对外可见
- 签名：`func (c Cents) Add(other Cents) (Cents, error)`
- 注释：Add 返回两笔金额之和。

| 参数 | 类型 |
|---|---|
| `other` | `Cents` |

- 返回：`Cents`、`error`
- 变更频度：该文件历史提交 1 次

<!-- src: shared/money/money.go:14-19 sha:0a33b89c anchor:"func (c Cents) Add(other Cents) (Cents, error) {" -->

#### `Cents.Valid`

- 种类：`method`，对外可见
- 签名：`func (c Cents) Valid() bool`
- 注释：Valid 判断金额是否可用于下单。

- 返回：`bool`
- 变更频度：该文件历史提交 1 次

<!-- src: shared/money/money.go:22-24 sha:126683a8 anchor:"func (c Cents) Valid() bool {" -->

#### `Cents.String`

- 种类：`method`，对外可见
- 签名：`func (c Cents) String() string`
- 注释：String 以「元」的形式格式化，仅用于展示。

- 返回：`string`

- 内部调用：`itoa`、`pad2`
- 变更频度：该文件历史提交 1 次

<!-- src: shared/money/money.go:27-35 sha:ea646889 anchor:"func (c Cents) String() string {" -->

### `web`

| 符号 | 种类 | 位置 | 文档注释 |
|---|---|---|---|
| `API_BASE` | var | `web/src/api.ts:3-3` | — |
| `Order` | interface | `web/src/api.ts:5-10` | — |
| `app` | var | `web/src/api.ts:12-12` | — |
| `orders` | var | `web/src/api.ts:17-17` | — |
| `listOrders` | function | `web/src/api.ts:31-37` | — |
| `resp` | var | `web/src/api.ts:32-32` | — |
| `getOrder` | function | `web/src/api.ts:39-48` | — |
| `resp` | var | `web/src/api.ts:40-40` | — |
| `port` | var | `web/src/api.ts:51-51` | — |

#### `API_BASE`

- 种类：`var`，对外可见
- 签名：`const API_BASE = process.env.API_BASE || "http://localhost:8080";`
- 变更频度：该文件历史提交 1 次

<!-- src: web/src/api.ts:3-3 sha:60987608 anchor:"const API_BASE = process.env.API_BASE || 'http://localhost:8080';" -->

#### `Order`

- 种类：`interface`，对外可见
- 签名：`export interface Order`
- 变更频度：该文件历史提交 1 次

<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

#### `app`

- 种类：`var`，对外可见
- 签名：`const app = express(); app.use(express.json()); /** 查询订单列表，透传到订单服务。 */ app.get("/api/orders", async (req, res) =>`
- 变更频度：该文件历史提交 1 次

<!-- src: web/src/api.ts:12-12 sha:0ba021d5 anchor:"const app = express();" -->

#### `orders`

- 种类：`var`，对外可见
- 签名：`const orders = await listOrders(); res.json(orders); }); /** 下单入口，校验金额为正后转发。 */ app.post("/api/orders", async (req, res) =>`
- 变更频度：该文件历史提交 1 次

<!-- src: web/src/api.ts:17-17 sha:3810e277 anchor:"const orders = await listOrders();" -->

### `tests`

`tests` 章节当前没有可执行实现或测试用例。现有代码中与测试相关的可观察对象主要是账单服务模块。

- **模块职责**：`services.billing` 负责将订单汇总为发票，并与第三方支付流水进行对账；模块提供账单数据库模型及发票查询 HTTP 接口。
- **对外 HTTP 接口**：
 - `GET /api/invoices`：由 `list_invoices` 处理。
 - 查询参数：`status`，可选字符串；未提供时使用 `issued`，因此接口默认查询已开具的发票。
 - `list_invoices` 会为每次请求创建独立的 SQLAlchemy `Session`；查询条件、结果序列化以及响应体格式在所给代码中未定义。
- **模块级公开符号**：
 - `app`：Flask 应用实例，承载 `/api/invoices` 路由。
 - `DATABASE_URL`：从环境变量 `BILLING_DATABASE_URL` 读取的数据库连接地址；变量缺失时，模块导入会抛出 `KeyError`。
 - `STRIPE_KEY`：从环境变量 `STRIPE_KEY` 读取，允许缺省为空字符串。
 - `CURRENCY`：结算币种配置，默认值为 `CNY`；可由环境变量 `BILLING_CURRENCY` 覆盖。
 - `engine`：依据 `DATABASE_URL` 创建的 SQLAlchemy Engine。
 - `Session`：绑定到 `engine` 的 SQLAlchemy Session 工厂。
- **内部关键类型 `Invoice`**：映射 `invoices` 表，表示一个客户在一个账期内的应付发票。
 - `id`：整数主键。
 - `order_id`：非空字符串，长度为 64，建立索引。
 - `customer`：非空字符串，长度为 128。
 - `amount_cents`：非空 `Numeric(14, 0)`，以整数分存储金额。
 - `currency`：非空字符串，长度为 8，默认 `CNY`。
 - `status`：非空字符串，长度为 32，默认 `draft`。
 - `created_at`：非空日期时间字段。
- **请求数据流**：`GET /api/invoices` 进入 `list_invoices` 后，函数先从查询字符串读取 `status`，再创建数据库 Session。所给片段未展示后续查询、响应构造或 Session 关闭过程。
- **并发与事务**：可见实现通过 `Session` 工厂按请求创建 Session，但片段中没有显式事务边界、`commit`、`rollback`、行锁或幂等键逻辑。`Invoice` 以 `order_id` 建立普通索引，不能据此认定其具备唯一约束或承担幂等职责。
- **异常传播**：
 - `BILLING_DATABASE_URL` 缺失会在模块导入阶段触发 `KeyError`。
 - 数据库地址无效时，Engine 创建阶段会产生 SQLAlchemy 异常。
 - 发票查询阶段出现的数据库异常如何映射为 HTTP 错误码，所给代码中未定义。
 - 第三方支付相关依赖通过 `requests` 引入，但所给代码未展示网络调用、第三方响应校验或异常转换逻辑。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 并发与事务

> 以下为从代码中可见的线索，是否构成并发风险需要人判断。

| 线索 | 位置 |
|---|---|
| 未发现并发相关代码 | — |

## 错误传播路径

| 处理方式 | 示例位置 |
|---|---|
| 检查并返回错误 | `services/order/main.go:39` |
| 构造新错误 | `services/order/store.go:31` |
| 抛出异常 | `web/src/api.ts:34` |
| 转为 HTTP 错误响应 | `services/order/main.go:45` |

- Web 网关只对下单请求执行本地字段校验：`customer` 为空、`amount_cents` 不是数字或小于等于零时，返回 HTTP 422，响应体为 `{"error":"invalid order"}`；该分支不会调用订单服务，也不会产生写入副作用。
- 当前下单处理器在校验通过后直接返回 HTTP 201 和 `{"ok":true}`，代码中没有调用 `Store.Create` 或订单服务，因此所展示的链路里不存在“已调用下单接口但只完成部分写入”的情况。
- 查询订单列表时，`listOrders` 对订单服务返回的非成功状态抛出 `Error`，错误消息保留下游 HTTP 状态码；响应体解析失败时也会由 `JSON.parse` 抛出异常。`GET /api/orders` 未捕获这些异常，也没有将它们映射为明确的对外错误码。
- `getOrder` 将订单服务返回的 HTTP 404 转换为 `null`，这是明确被吞掉并按“订单不存在”处理的一类错误；其他非成功状态仍会抛出 `Error`，同样保留下游状态码。
- 订单服务的持久化边界由 `Store` 接口定义：`Create` 以 `error` 表示写入失败，`Get` 以 `(Order, error)` 表示读取失败，`List` 以 `(Order, error)` 表示查询失败。调用方必须显式处理这些错误；现有片段没有展示服务内部实现，因此不能从代码中确认是否存在重试、错误包装、事务回滚或锁机制。
- `Order` 在服务侧使用 `int64` 表示 `amount_cents`，在 Web 侧使用 `number` 表示同一字段；两层之间尚无金额序列化或精度校验逻辑被展示。
- 所展示的 Web 层错误路径中没有统一错误码表，也没有从订单服务状态码到网关响应码的转换规则；可确认的对外业务错误码只有下单参数校验失败时的 HTTP 422。

<!-- src: web/src/api.ts:1-56 sha:ea0aac65 anchor:"import express from 'express';" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: services/order/main.go:22-26 sha:21159bb1 anchor:"type Store interface {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->
