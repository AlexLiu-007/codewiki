# 业务说明

> **读者**：产品、新同事、外部对接方
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 价值主张

账单服务为客户将订单汇总为发票，并核对第三方支付流水，帮助业务方管理客户应付金额与收款对账。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 业务域与模块映射

代码里的模块边界是最硬的事实，先照实列出，再说明每个模块承担的业务职责。

| 模块 | 文件 | 行数 | 语言 | 依赖的其他模块 |
|---|---:|---:|---|---|
| `services/billing` | 3 | 149 | Python | — |
| `services/order` | 3 | 171 | Go | shared |
| `(root)` | 2 | 43 | Dotenv/Markdown | — |
| `db` | 2 | 23 | SQL | — |
| `shared` | 2 | 57 | Go | — |
| `web` | 2 | 75 | JSON/TypeScript | — |
| `tests` | 1 | 24 | Python | — |

### `services/billing`

<!-- src: services/billing/app.py:1-1 sha:3f62c538 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

账单服务将订单汇总为发票，并用于核对第三方支付流水，使客户应付金额、开具状态与支付侧信息能够围绕统一账单进行管理。

- **业务价值主张**：把订单形成的客户应付金额转换为可开具、可查询的发票记录，并在开具时通知支付网关，支持后续支付对账。
- **核心业务对象**：
 - **发票（`Invoice`）**：对应一个客户在一个账期内的应付总额，是账单服务管理的核心对象。
 - **订单关联（`order_id`）**：发票记录关联的订单标识；客户和金额随发票一起保存。
 - **支付网关通知（`notify_gateway`）**：发票开具后触发的外部通知动作，用于将已开具发票传递给支付侧。
- **发票生命周期**：
 1. 发票以 `draft`（草稿）状态创建，金额、客户、结算币种和创建时间等记录随发票保存；结算币种默认值为人民币 `CNY`。
 2. 通过 `POST /api/invoices/<id>` 发起开具请求，将草稿发票状态变更为 `issued`（已开具），提交保存后通知支付网关。
 3. 通过 `GET /api/invoices` 查询发票；默认返回 `issued` 状态的发票，也可以通过 `status` 参数按状态过滤。
- **主要用例与触发方式**：
 - **查询发票列表**：调用 `GET /api/invoices`；默认查看已开具发票，传入 `status` 可查看指定状态的发票。
 - **开具发票**：调用 `POST /api/invoices/<id>`，指定发票标识触发开具和支付网关通知。
 - **通知支付网关**：发票从草稿成功开具并提交后自动执行 `notify_gateway(inv)`。
- **代码强制执行的业务规则与不变式**：
 - 发票必须具有订单标识、客户、金额、币种、状态和创建时间；这些字段均不允许为空。
 - 发票金额以分为单位存储，字段为 `amount_cents`，精度为 14 位、0 位小数。
 - 发票结算币种通过 `BILLING_CURRENCY` 配置，默认值为 `CNY`；单张发票的 `currency` 默认值同样为 `CNY`。
 - 只有 `draft` 状态的发票可以被开具；已经不是草稿的发票再次发起开具请求时，接口返回 HTTP `409` 和 `invoice already issued` 错误。
 - 开具操作先将状态设为 `issued` 并提交事务，再通知支付网关；因此支付网关通知发生在发票状态变更提交之后。

| 业务概念 | 代码中的名称或表示 | 说明 |
| --- | --- | --- |
| 发票 | `Invoice` / `invoices` | 账单服务的核心业务对象 |
| 客户应付总额 | `amount_cents` | 以分为单位保存的发票金额 |
| 客户 | `customer` | 发票对应的客户标识 |
| 账期 | 发票模型定义中的“一个账期” | 发票所覆盖的计费周期；当前模型未单独提供账期字段 |
| 结算币种 | `currency` | 发票金额所使用的币种，默认人民币 `CNY` |
| 草稿 | `draft` | 发票尚未开具的初始状态 |
| 已开具 | `issued` | 发票完成开具并可被默认查询到的状态 |
| 支付网关通知 | `notify_gateway` | 发票开具后执行的支付侧通知动作 |
| 第三方支付流水 | 账单服务定位中的对账对象 | 账单服务声明用于核对的第三方支付流水；当前展示代码未提供独立的流水模型或查询接口 |

<!-- src: services/billing/app.py:1-60 sha:010414b4 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

### `services/order`

<!-- src: services/order/go.mod:1-1 sha:4e20b04c anchor:"module example.com/order" -->

订单模块以订单为核心业务对象，用于记录订单的客户、金额和状态。订单金额以分为单位保存，并通过 `amount_cents` 对外暴露；订单标识、客户信息和状态分别对应 `id`、`customer` 和 `status` 字段。前端 API 使用 `Order` 接口接收相同的订单数据结构，其中订单标识和客户信息为字符串，金额为数值，状态为字符串。

该模块的模块名为 `example.com/order`，与订单业务域相对应。当前代码片段明确体现了订单数据及其字段结构，但未提供订单状态流转、客户信息校验或金额计算规则的业务定义。

<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

### `(root)`

订单服务必须配置数据库连接串；缺失该配置时，进程拒绝启动。<!-- src: .env.example:1-1 sha:444d6c40 anchor:"# 订单服务数据库连接串（必填，缺失则进程拒绝启动）" -->

### `db`

`db` 模块为订单业务提供统一的状态语义：系统通过订单状态区分待支付、已支付和已取消，使订单当前阶段可被业务处理与接口对接方识别。

核心业务对象是**订单（Order）**，包含订单标识、客户、金额和状态四类信息。订单金额以“分”为单位，状态字段默认取值为 `pending`。

订单状态的业务生命周期为：

- **待支付（`pending`）**：数据库中新增的订单未显式指定状态时使用该值；迁移前的既有订单也会自动归入该状态。
- **已支付、已取消**：订单业务用于区分已支付与已取消两种非默认状态。

主要用例包括：

- **记录订单**：持久化订单标识、客户、金额和状态。
- **识别订单状态**：根据 `status` 判断订单处于待支付、已支付或已取消类别。
- **传递订单信息**：服务层对象与 Web API 均可表达订单标识、客户、金额和状态。
- **兼容既有订单**：增加状态字段时，既有订单无需单独回填即可获得默认状态。

代码强制执行的业务规则与不变式包括：

- 订单状态必须存在；`status` 为 `VARCHAR(32) NOT NULL`，不能写入空状态。
- 未显式提供状态时，数据库自动写入 `pending`。
- 状态字段长度上限为 32 个字符。
- 既有订单迁移后统一视为待支付，不要求执行额外回填脚本。
- 金额加法只接受非负金额；任一加数为负时返回 `ErrNegative`，结果金额为 0，不执行加法。

术语映射如下：

| 业务概念 | 代码名称 | 说明 |
|---|---|---|
| 订单 | `Order` | 服务层订单对象。 |
| 订单标识 | `Order.id` / `id` | 订单的字符串标识。 |
| 客户 | `Order.customer` / `customer` | 订单关联的客户信息。 |
| 金额（分） | `Order.amount_cents` / `amount_cents` | 以分为单位的订单金额。 |
| 金额值 | `Cents` | 共享金额类型，可进行非负金额加法。 |
| 订单状态 | `Order.status` / `status` | 区分待支付、已支付和已取消。 |
| 待支付 | `pending` | 状态字段的默认值，也是既有订单迁移后的状态。 |

<!-- src: db/migrations/001_add_order_status.sql:1-1 sha:6621aee6 anchor:"-- 增加订单状态字段，用于区分待支付/已支付/已取消。" -->

<!-- src: db/migrations/001_add_order_status.sql:1-4 sha:95a450d3 anchor:"-- 增加订单状态字段，用于区分待支付/已支付/已取消。" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: shared/money/money.go:14-19 sha:0a33b89c anchor:"func (c Cents) Add(other Cents) (Cents, error) {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

### `shared`

<!-- src: shared/go.mod:1-1 sha:c4d774dd anchor:"module example.com/shared" -->

`shared` 是以 `example.com/shared` 为模块路径的 Go 模块，使用 Go 1.21。现有代码证据仅包含模块声明与 Go 版本信息，未定义该模块面向的具体业务、核心业务对象、生命周期、使用场景、触发方式或业务规则；因此无法从当前片段进一步确定其在业务流程中的职责边界。

<!-- src: shared/go.mod:1-4 sha:492e8853 anchor:"module example.com/shared" -->

### `web`

`web` 是订单业务的 Web 网关，为订单查询和下单请求提供统一入口，使客户端能够读取订单列表、按订单标识查询订单，并提交新的下单请求。

核心业务对象是“订单”（代码类型 `Order`），包含订单标识 `id`、客户 `customer`、以分为单位的金额 `amount_cents` 和订单状态 `status`。订单由订单服务返回：列表查询会获取并返回订单集合，按标识查询会获取单个订单；服务返回“未找到”时，对应结果为 `null`。下单请求以客户和金额描述新建订单意图，校验通过后接口返回创建成功，但当前实现中未包含持久化或订单状态推进逻辑；具体状态取值及状态转换也未在代码中定义。

主要用例及触发方式包括：

- **查询订单列表**：客户端发送 `GET /api/orders`，网关调用订单服务并返回订单数组。
- **提交订单**：客户端发送 `POST /api/orders`，请求体提供 `customer` 和 `amount_cents`；校验通过时返回 HTTP 201 及 `{ "ok": true }`。
- **查询单个订单**：调用 `getOrder(id)` 并传入订单标识，网关向订单服务请求对应订单，并对标识执行 URL 编码。

下单请求必须提供非空的 `customer`，且 `amount_cents` 必须为大于零的数字；任一条件不满足时，接口返回 HTTP 422 和 `{ "error": "invalid order" }`，并停止后续处理。订单服务对列表查询或单笔查询返回非成功状态且不是 404 时，查询函数抛出包含服务响应状态码的错误。

术语映射如下：代码中的 `Order` 对应业务中的“订单”，`id` 对应“订单标识”，`customer` 对应“客户”，`amount_cents` 对应“以分为单位的订单金额”，`status` 对应“订单状态”，`API_BASE` 对应“订单服务基础地址”。

<!-- src: web/src/api.ts:1-1 sha:c7f355c6 anchor:"import express from 'express';" -->

<!-- src: web/src/api.ts:1-56 sha:ea0aac65 anchor:"import express from 'express';" -->

### `tests`

- `tests` 模块验证订单创建相关业务规则。订单服务与 Web API 共享同一套订单对象定义，使服务端处理逻辑和前端调用方对订单字段及其单位形成一致契约。
- 核心业务对象是**订单**。订单包含标识 `id`、客户 `customer`、金额 `amount_cents` 和状态 `status`。现有证据覆盖创建订单这一环节；创建后的状态流转及终态在所给代码中未定义。
- **创建订单**是当前可确认的主要用例。订单金额以“分”为最小货币单位：服务端使用 `int64` 保存，前端接口使用 `number` 接收；订单标识、客户和状态均以字符串表示。
- 字段类型构成代码强制执行的对象契约。调用方使用错误的数据类型时，前端 TypeScript 类型检查会拒绝该调用；服务端内部代码若使用不匹配的字段类型，也无法通过 Go 编译。现有证据未体现对订单状态取值、金额范围或客户名称内容的额外校验。
- 术语映射：业务中的“订单”在服务端和 Web API 中均称为 `Order`；业务中的“订单金额（分）”对应服务端 `Amount` / `amount_cents` 和前端 `amount_cents`；业务中的“订单状态”对应 `Status` / `status`；业务中的“客户”对应 `Customer` / `customer`；业务中的“订单标识”对应 `ID` / `id`。

<!-- src: tests/test_order.py:1-1 sha:526342d1 anchor:"'''订单创建的业务规则测试。'''" -->

<!-- src: services/order/go.mod:1-10 sha:79dbfc3d anchor:"module example.com/order" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

## 核心业务对象

以下数据表由代码/迁移中抽取，可作为业务对象的候选起点：

- `invoices`（sql，db/schema.sql）
- `orders`（sql，db/schema.sql）

系统围绕客户订单与应付发票记录订单处理过程：订单用于承载客户、金额和当前业务状态，发票用于汇总一个客户在一个账期内的应付金额，并保留币种、开票状态与创建时间。

- **订单（Order）**：订单是系统中的核心业务对象，包含唯一标识、客户、金额（分）和状态。状态用于区分待支付、已支付和已取消；数据库为既有订单数据补齐 `pending` 默认值，无需额外回填。订单状态由数据库保证非空，省略状态时使用 `pending`；当前证据未显示非法状态值或非法状态跳转会被拒绝。
- **发票（Invoice）**：一张发票对应一个客户在一个账期内的应付总额，关联订单，并记录客户、金额（分）、币种、状态和创建时间。发票创建时使用 `draft` 状态和 `CNY` 币种默认值；订单、客户、金额、币种、状态及创建时间均不能为空。现有模型未定义独立的归档标识，也未展示从草稿发票到其他状态或归档状态的流转规则。
- **主要用例**：业务记录先形成订单，再围绕订单生成发票；前端执行 API 层的订单列表调用时，通过 `listOrders` 取得订单列表。代码明确呈现的订单状态包括待支付、已支付和已取消，但未展示这些状态的具体触发动作或迁移操作。
- **业务规则与不变式**：订单必须具有状态，缺失时按 `pending` 处理，历史订单兼容同一默认值。发票必须关联一个订单并归属于一个客户，其应付金额、币种、状态和创建时间必须完整；金额以最小货币单位或分为单位保存，避免依赖浮点数表达金额。金额字段的存储类型不同：订单使用 64 位整数，发票使用精度为 14、标度为 0 的数值类型，但现有代码未展示两者的自动一致性校验。

| 业务概念 | 代码或数据名称 | 说明 |
|---|---|---|
| 订单 | `Order` / `orders` | 客户订单主对象及其数据表 |
| 客户 | `Order.customer` / `Invoice.customer` | 订单所属客户，也是发票对应的客户 |
| 订单状态 | `Order.status` / `orders.status` | 表示待支付、已支付或已取消 |
| 发票 | `Invoice` / `invoices` | 客户在一个账期内的应付总额记录 |
| 发票状态 | `Invoice.status` | 新建发票默认使用 `draft` |
| 金额（分） | `Order.amount_cents` / `Invoice.amount_cents` | 订单金额和发票应付金额均以“分”为单位 |
| 币种 | `Invoice.currency` | 使用货币代码表示，发票默认币种为 `CNY` |

<!-- src: db/migrations/001_add_order_status.sql:1-4 sha:95a450d3 anchor:"-- 增加订单状态字段，用于区分待支付/已支付/已取消。" -->
<!-- src: services/billing/app.py:22-33 sha:1eed0369 anchor:"class Invoice(Base):" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->
<!-- src: web/src/api.ts:17-17 sha:3810e277 anchor:"const orders = await listOrders();" -->

## 业务规则与不变式

> 只写代码里真正强制执行的规则。每条都要能指到校验代码。

| 规则 | 强制点（文件:行） | 违反后果 |
|---|---|---|
## 术语表

| 业务术语 | 代码标识符 | 备注 |
|---|---|---|
