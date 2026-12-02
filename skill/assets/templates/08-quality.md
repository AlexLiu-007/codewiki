# 质量与风险

> **读者**：Tech Lead、评审者
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 测试地图

| 测试文件 | 语言 | 覆盖的模块 |
|---|---|---|
| `tests/test_order.py` | | tests |


## 测试覆盖盲区

> 按「模块是否被任何测试文件引用」机械判定，不是覆盖率数字。

**无测试的模块（3/5）**——这是本文档里最值得行动的清单：

- `services/billing`
- `shared`
- `web`

**有测试引用的模块（2）**：`services/order`、`tests`


## 信任边界与输入校验

- **不可信输入入口**：`GET /api/invoices` 的查询参数 `status` 由 Flask 解析，并通过 `request.args.get("status", "issued")` 读取；请求未携带该参数时使用默认值 `issued`。
- **校验位置**：在所提供的代码范围内，`status` 读取后未出现状态值白名单、长度限制或类型转换等校验；当前可见逻辑仅包含默认值处理，因此无法确认该参数在实际查询使用前是否受约束。
- **其他输入来源**：数据库地址、Stripe 密钥和结算币种来自进程环境变量，不属于该 HTTP 请求参数入口；其中 `BILLING_DATABASE_URL` 缺失会直接触发环境变量读取错误，`STRIPE_KEY` 与 `BILLING_CURRENCY` 在未配置时分别回退为空字符串和 `CNY`。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 风险登记

**测试地图**

| 行为 | 当前测试事实 | 覆盖结论 |
|---|---|---|
| 正常下单返回 `201` 并落库 | `test_create_order` 构造固定 payload，只断言 `payload["amount_cents"] > 0`；测试文件未调用订单服务，也没有断言 HTTP 状态码或数据库写入 | 未覆盖服务响应与持久化，仅覆盖测试数据满足正金额断言 |
| 金额必须为正 | `test_create_order_rejects_non_positive_amount` 遍历 `0`、`-1`、`-100`，并验证断言抛出 `AssertionError` | 覆盖了本地断言逻辑；未证明订单服务会拒绝这些输入 |
| 必须提供客户 | `test_create_order_requires_customer` 在 `customer` 为空时通过条件分支执行 `assert True`，不会使测试失败 | 未形成有效的必填客户行为覆盖 |
| 订单字段契约 | Go 的 `Order` 包含 `id`、`customer`、`amount_cents`、`status` 四个字段；TypeScript 的 `Order` 接口也定义相同字段 | 仅能确认两侧字段名称和类型形态一致；测试未覆盖 JSON 字段映射、数据库字段映射或状态流转 |
| 订单创建调用链 | 测试模块仅导入 `pytest`，所示测试未导入或调用 `services/order` | 服务入口、路由、校验、落库链路均未被测试触达 |

**信任边界**

可从代码中确认的数据边界位于 Web 端的订单数据契约与服务端订单结构之间：Web 端 `Order` 接收或表示 `id`、`customer`、`amount_cents`、`status`，服务端 `Order` 通过 JSON 标签接收前四个字段中的 `id`、`customer`、`amount_cents`、`status`，并通过 `db` 标签映射到同名列。

当前片段显示的金额校验只有测试中的 `amount_cents > 0` 断言，测试注释要求该规则与订单服务保持一致；没有证据表明服务端存在同等校验。客户字段的检查同样只存在于测试条件分支，且不会拒绝空值。`id`、`status` 以及类型、长度、格式和允许值均未在所示边界上得到校验。服务模块仅能确认依赖 `lib/pq`、`uuid` 和 `mux`，所示代码没有暴露具体输入入口或中间件。

**风险登记**

以下排序依据是规则失效可能造成的影响，以及当前测试直接触达相关规则的概率。

| 排序 | 风险点 | 影响 | 概率 | 证据 |
|---|---|---|---|---|
| 1 | 金额不变式未在服务端得到验证 | 高 | 中 | 业务规则要求金额为正，但测试只验证自身断言，未调用订单服务 |
| 2 | 空客户未被测试拒绝 | 高 | 中 | `test_create_order_requires_customer` 在空客户时仍通过 |
| 3 | “返回 201 并落库”未形成回归保护 | 高 | 中 | 测试名称及说明描述该行为，但断言仅检查金额 |
| 4 | Web 与 Go 订单契约缺少自动一致性检查 | 中 | 中 | 两端分别维护同名字段，但没有共享 schema 或契约测试 |
| 5 | `status` 及其状态流转未被测试覆盖 | 中 | 中 | 两端结构都包含 `status`，订单创建测试未使用或断言该字段 |

**性能敏感路径**

从现有证据看，订单创建是唯一被明确描述的业务路径，但测试没有发起订单创建调用，也没有数据库写入或状态码断言。所示片段不包含基准测试、并发测试、查询次数、响应耗时或资源使用数据，因此没有可记录的已观测瓶颈。金额判断本身仅是常数时间断言，不能据此推断服务实现的性能特征。

<!-- src: tests/test_order.py:1-5 sha:b24c39cc anchor:"'''订单创建的业务规则测试。'''" -->
<!-- src: services/order/go.mod:1-10 sha:79dbfc3d anchor:"module example.com/order" -->
<!-- src: tests/test_order.py:1-25 sha:0a6a58d4 anchor:"'''订单创建的业务规则测试。'''" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

现有测试样例（`tests/test_order.py`）：

<!-- src: tests/test_order.py:1-5 sha:b24c39cc anchor:"'''订单创建的业务规则测试。'''" -->
