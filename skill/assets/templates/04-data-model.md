# 数据模型

> **读者**：后端、数据分析、DBA
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 实体清单

| 表/模型 | 来源 | 定义位置 | 字段 |
|---|---|---|---|
| `invoices` | sql | `db/schema.sql:10` | id, order_id, customer, amount_cents, currency, status, created_at |
| `orders` | sql | `db/schema.sql:2` | id, customer, amount_cents, status, created_at |

## 关系图

```mermaid
erDiagram
  invoices {
    id
    order_id
    customer
    amount_cents
    currency
    status
    created_at
  }
  orders {
    id
    customer
    amount_cents
    status
    created_at
  }
```

**实体与主外键关系**

- `invoices.id` 是发票主键，类型为整数且不允许为空。
- `invoices.order_id` 是非空、带索引的字符串字段，保存关联订单的标识。现有模型未声明数据库外键，因此不能据此认定 `invoices.order_id` 受到 `orders.id` 的外键约束。
- 订单创建语句向 `orders` 写入 `id`、`customer`、`amount_cents` 和 `status`；`id` 为空时写入被拒绝。所给代码未包含 `orders` 表的 DDL，无法确认其主键定义。
- 代码片段中未配置 `ON UPDATE` 或 `ON DELETE` 级联行为，也未出现删除订单或发票的逻辑；订单删除后发票如何处理，不由现有证据决定。

**字段语义与约束**

| 实体 | 字段 | 语义 | 约束与默认值 |
|---|---|---|---|
| `invoices` | `id` | 发票主键 | 整数主键，非空 |
| `invoices` | `order_id` | 关联订单标识 | `String(64)`，非空，建立索引 |
| `invoices` | `customer` | 发票所属客户 | `String(128)`，非空 |
| `invoices` | `amount_cents` | 发票应付金额，以最小货币单位表示 | `Numeric(14, 0)`，非空 |
| `invoices` | `currency` | 金额币种 | `String(8)`，非空，默认值为 `CNY` |
| `invoices` | `status` | 发票状态 | `String(32)`，非空，默认值为 `draft` |
| `invoices` | `created_at` | 发票创建时间 | `DateTime`，非空；模型未设置数据库默认值 |
| `orders` | `id` | 订单标识 | 字符串；创建订单时不得为空 |
| `orders` | `customer` | 订单所属客户 | 字符串 |
| `orders` | `amount_cents` | 订单金额，以最小货币单位表示 | 后端使用 `int64`；共享金额类型同样以 `int64` 表示分 |
| `orders` | `status` | 订单状态 | 字符串；通过 `Create` 写入时固定为 `pending` |

`Invoice` 的模型说明将一张发票限定为某客户在一个账期内的应付总额，但字段定义中没有客户标识、账期标识或相应唯一约束，因此该范围目前只体现在模型说明中。

<!-- src: services/billing/app.py:22-33 sha:1eed0369 anchor:"class Invoice(Base):" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: services/order/store.go:29-38 sha:f6c50d5d anchor:"func (s *sqlStore) Create(o main.Order) error {" -->
<!-- src: shared/money/money.go:11-11 sha:d0aaf03a anchor:"type Cents int64" -->

## 字段明细

> 类型、约束、默认值直接解析自 DDL 与 ORM 定义；只有「业务语义」需要人补。

### `invoices`

| 字段 | 类型 | 约束 | 默认值 |
|---|---|---|---|
| `id` | `SERIAL` | PRIMARY KEY | — |
| `order_id` | `VARCHAR(64)` | NOT NULL REFERENCES … | — |
| `customer` | `VARCHAR(128)` | NOT NULL | — |
| `amount_cents` | `BIGINT` | NOT NULL | — |
| `currency` | `VARCHAR(8)` | NOT NULL | 'CNY' |
| `status` | `VARCHAR(32)` | NOT NULL | 'draft' |
| `created_at` | `TIMESTAMP` | NOT NULL | now() |

`invoices` 用于保存发票记录，一张发票对应一个客户在一个账期内的应付总额。表结构如下：

- `id`：发票主键，使用自增整数生成。
- `order_id`：关联订单的外键，长度最多 64 个字符且不能为空，必须引用 `orders(id)`；该字段建立了索引。
- `customer`：开票客户名称，长度最多 128 个字符且不能为空。
- `amount_cents`：发票金额，以分为单位存储且不能为空；SQL 模型使用 `BIGINT`，应用模型使用 `Numeric(14, 0)`。
- `currency`：币种，长度最多 8 个字符且不能为空，默认值为 `CNY`。
- `status`：发票状态，长度最多 32 个字符且不能为空，默认值为 `draft`。
- `created_at`：发票创建时间，不能为空，默认使用当前时间。

<!-- src: db/schema.sql:10-21 sha:2b221b3b anchor:"CREATE TABLE invoices (" -->

<!-- src: services/billing/app.py:22-33 sha:1eed0369 anchor:"class Invoice(Base):" -->

### `orders`

| 字段 | 类型 | 约束 | 默认值 |
|---|---|---|---|
| `id` | `VARCHAR(64)` | PRIMARY KEY | — |
| `customer` | `VARCHAR(128)` | NOT NULL | — |
| `amount_cents` | `BIGINT` | NOT NULL | — |
| `status` | `VARCHAR(32)` | NOT NULL | 'pending' |
| `created_at` | `TIMESTAMP` | NOT NULL | now() |

`orders` 表保存订单主记录；`invoices.order_id` 通过外键引用 `orders.id`，每个发票关联一张订单。

- `id`：订单标识，类型为 `VARCHAR(64)`，是主键；创建订单时必须提供非空值。
- `customer`：订单对应的客户信息，类型为 `VARCHAR(128)`，不能为空。
- `amount_cents`：订单金额，以分为单位存储，类型为 `BIGINT`，不能为空。
- `status`：订单状态，类型为 `VARCHAR(32)`，不能为空，默认值为 `pending`；状态用于区分待支付、已支付和已取消。
- `created_at`：订单创建时间，类型为 `TIMESTAMP`，不能为空，默认使用数据库当前时间 `now`。

订单服务写入新记录时显式提交 `pending` 状态，因此新建订单初始状态与数据库字段默认值一致。Go 与前端订单模型均映射 `id`、`customer`、`amount_cents` 和 `status` 四个业务字段。

Schema 演进中，`001_add_order_status.sql` 增加 `status` 字段；该迁移通过非空约束和 `pending` 默认值兼容已有订单，无需额外回填脚本。现有表结构未定义归档字段、删除约束或数据保留期限。

<!-- src: db/schema.sql:2-17 sha:8194beb2 anchor:"CREATE TABLE orders (" -->

<!-- src: db/migrations/001_add_order_status.sql:1-4 sha:95a450d3 anchor:"-- 增加订单状态字段，用于区分待支付/已支付/已取消。" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: services/order/store.go:29-38 sha:f6c50d5d anchor:"func (s *sqlStore) Create(o main.Order) error {" -->
<!-- src: shared/money/money.go:11-11 sha:d0aaf03a anchor:"type Cents int64" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

## Schema 演进

- `db/migrations/001_add_order_status.sql`

订单数据以 `orders` 表为持久化对象，服务端使用 `Order` 模型映射订单字段，接口层通过 `Order` 接口向客户端暴露相同字段。

- `id`：订单标识，服务端与客户端均使用字符串表示；当前迁移片段未给出其数据库列类型、主键声明或长度约束。
- `customer`：客户标识，以字符串形式存储；当前证据未显示客户实体、外键关联或数据库约束。
- `amount_cents`：订单金额，单位为分；服务端使用 `int64` 表示，客户端使用 `number` 表示。金额计算由 `Cents.Add` 完成，任意参与相加的金额为负数时返回错误。
- `status`：订单状态，服务端与客户端均使用字符串表示。数据库字段为 `VARCHAR(32)`，约束为 `NOT NULL`，默认值为 `'pending'`。

当前提供的模型和接口中没有显示订单与客户表之间的外键关系，`customer` 仅作为订单自身字段保存；现有迁移片段也未展示 `id` 的主键定义，因此无法从这些代码片段确认数据库主键、外键及其约束配置。

Schema 演进记录如下：

1. `001_add_order_status.sql` 为 `orders` 表增加 `status` 字段，用于区分待支付、已支付和已取消状态。该迁移将字段定义为 `VARCHAR(32) NOT NULL DEFAULT 'pending'`，因此旧数据会被自动填充为 `pending`，无需额外回填脚本。该变更通过默认值和非空约束保持既有订单数据可继续写入，但新增状态值仍受 32 个字符的字段长度限制。

现有证据仅包含状态字段新增迁移，未提供订单创建、归档、删除或保留期限相关的数据生命周期定义。

<!-- src: db/migrations/001_add_order_status.sql:1-4 sha:95a450d3 anchor:"-- 增加订单状态字段，用于区分待支付/已支付/已取消。" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: shared/money/money.go:14-19 sha:0a33b89c anchor:"func (c Cents) Add(other Cents) (Cents, error) {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->
