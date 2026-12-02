# 运维与配置

> **读者**：SRE、值班同学
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 配置矩阵

| 变量 | 读取位置 | 默认值 | 缺失后果 | 说明 |
|---|---|---|---|---|
| `API_BASE` | `web/src/api.ts:3` | http://localhost:8080 | 可选，缺省用 `http://localhost:8080` | env |
| `BILLING_CURRENCY` | `services/billing/app.py:16` | CNY | 可选，缺省用 `CNY` | env |
| `BILLING_DATABASE_URL` | `services/billing/app.py:13` | <redacted> | **必填**，缺失则启动即报错 | env |
| `BILLING_PORT` | `services/billing/app.py:88` | 8081 | 可选，缺省用 `8081` | env |
| `NODE_ENV` | `web/src/api.ts:50` | （无默认） | 需确认（代码中未见显式校验） | env |
| `ORDER_DB_DSN` | `services/order/main.go:29` | <redacted> | **必填**，进程退出（log.Fatal） | env |
| `ORDER_PORT` | `services/order/main.go:33` | 8080 | 可选，缺省用 `8080` | env |
| `RECONCILE_TOLERANCE_CENTS` | `services/billing/reconcile.py:14` | 0 | 可选，缺省用 `0` | env |
| `STRIPE_KEY` | `services/billing/app.py:14` | sk_test_placeholder_value | 可选，缺省用 `sk_test_placeholder_value` | env |
| `WEB_PORT` | `web/src/api.ts:51` | 3000 | 可选，缺省用 `3000` | env |

> 「缺失后果」由读取点之后的控制流推断（如 `log.Fatal`、`panic`、`raise`）。
> 标为**需确认**的，是代码里看不出明确后果的，必须人工补充。

## 部署拓扑

**配置矩阵**

| 环境变量 | 用途 | 默认值 | 缺省行为 | 是否必填 |
|---|---|---|---|---|
| `BILLING_DATABASE_URL` | 创建账单服务的 SQLAlchemy 数据库引擎，连接发票数据所在数据库 | 无 | 模块导入时通过 `os.environ` 读取；未设置会直接抛出 `KeyError`，服务无法完成初始化 | 是 |
| `STRIPE_KEY` | 保存用于访问第三方支付服务的密钥 | 空字符串 | 未设置时变量值为空字符串，不会在模块导入阶段触发异常 | 否 |
| `BILLING_CURRENCY` | 指定账单结算币种 | `CNY` | 未设置时使用人民币 `CNY` | 否 |

以上配置均在账单服务模块加载时读取，因此数据库连接地址必须在启动进程前注入；`STRIPE_KEY` 和 `BILLING_CURRENCY` 未注入时仍可完成模块初始化。

**部署拓扑**

```mermaid
flowchart LR
 Client[API 客户端] -->|GET /api/invoices| Billing[账单服务]
 Billing -->|BILLING_DATABASE_URL| Database[(发票数据库)]
 Billing -.->|STRIPE_KEY| Payment[第三方支付服务]
 Billing -->|BILLING_CURRENCY| Currency[结算币种]
```

账单服务对外提供 `GET /api/invoices` 接口，发票记录写入由 `BILLING_DATABASE_URL` 指向的数据库；`STRIPE_KEY` 对应第三方支付访问密钥，结算币种由 `BILLING_CURRENCY` 控制。

**启动顺序**

1. 创建 Flask 应用。
2. 读取 `BILLING_DATABASE_URL`；该变量缺失时，进程在模块导入阶段失败。
3. 读取 `STRIPE_KEY` 和 `BILLING_CURRENCY`，未提供时分别使用空字符串和 `CNY`。
4. 使用数据库地址创建 SQLAlchemy Engine。
5. 创建绑定到该 Engine 的 Session 工厂。
6. 注册 `GET /api/invoices` 路由；请求进入后创建数据库 Session，并按查询参数 `status` 过滤发票，默认状态为 `issued`。

```bash
python -c "import services.billing.app"
```

该命令可用于检查模块能否完成初始化；执行前必须提供 `BILLING_DATABASE_URL`。若出现 `KeyError: 'BILLING_DATABASE_URL'`，应检查启动环境或部署配置是否向进程注入了该变量。

**故障排查**

| 症状 | 可能原因 | 检查命令 | 处置动作 |
|---|---|---|---|
| 进程启动时报 `KeyError: 'BILLING_DATABASE_URL'` | 启动环境缺少数据库连接地址 | `python -c "import os; print(os.environ.get('BILLING_DATABASE_URL'))"` | 向进程环境注入有效的 `BILLING_DATABASE_URL` 后重新启动 |
| 发票列表请求无法访问数据库 | 数据库地址不可达、认证失败或目标数据库不可用 | `python -c "import os; print(os.environ.get('BILLING_DATABASE_URL'))"` | 核对注入的地址、数据库网络连通性及账号权限 |
| 返回的发票使用非预期币种 | 环境中存在显式的 `BILLING_CURRENCY` 配置 | `python -c "import os; print(os.environ.get('BILLING_CURRENCY', 'CNY'))"` | 按部署环境要求修正 `BILLING_CURRENCY`；未配置时默认使用 `CNY` |
| 查询结果未包含预期状态的发票 | 请求未传 `status`，或传入的状态值与目标记录不一致 | `curl "http://<服务地址>/api/invoices"` | 显式传入 `status` 参数重新查询；该参数缺省

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 可观测性

**日志**（从代码中识别到的记录方式）：

| 方式 | 示例位置 |
|---|---|
| 标准日志输出 | `services/order/main.go:58` |
| Python logging | `services/billing/reconcile.py:11` |
| 控制台日志 | `web/src/api.ts:53` |

**健康检查**：未发现 health/ready/live 类端点。部署编排需要探活时需额外实现。

**指标与告警**：当前代码未提供独立指标端点、结构化日志格式或内置告警阈值，监控应围绕服务进程、HTTP 状态码及业务状态采集。以下状态可直接作为健康判断依据：

- Web 网关启动成功时会输出 `web gateway listening on <端口>`；未出现该日志表示进程未成功监听端口。
- `GET /api/orders` 返回 `200` 且响应体为订单数组，表示订单服务查询成功；订单服务返回非 `2xx` 时，Web 网关会抛出包含上游状态码的错误。
- `GET /api/orders/<id>` 返回 `404` 表示指定订单不存在；其他非 `2xx` 响应表示请求失败；请求成功时返回订单及其 `id`、`customer`、`amount_cents`、`status` 字段。
- `POST /api/orders` 返回 `201` 表示下单入口已接受请求；客户名为空、金额不是数字或金额不大于零时返回 `422` 和 `invalid order`。
- 账单列表默认只查询 `issued` 状态的发票，也可通过 `status` 参数查询其他状态；这意味着仅检查默认列表可能遗漏草稿或其他状态的数据。
- 尝试开具非 `draft` 发票时返回 `409` 和 `invoice already issued`；草稿发票成功开具后会更新为 `issued` 并提交数据库事务。

可将以下现象视为服务异常：Web 网关持续无法连接订单服务、订单查询出现非 `2xx`、合法下单请求未返回 `201`、账单接口异常退出，以及持续出现 `422` 或 `409`。告警阈值需要结合部署环境的流量基线设置，不能从现有代码中确定固定数值。

<!-- src: services/billing/app.py:1-60 sha:010414b4 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->
<!-- src: web/src/api.ts:1-56 sha:ea0aac65 anchor:"import express from 'express';" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->

## 故障排查手册

- **账单服务无法启动**
 - 可能原因：未设置 `BILLING_DATABASE_URL`。该变量通过 `os.environ` 直接读取，缺失时模块导入会抛出 `KeyError`。
 - 检查命令：
 ```bash
 python -c 'import os; print("configured" if os.environ.get("BILLING_DATABASE_URL") else "missing")'
 ```
 - 处置动作：在服务启动环境中配置 `BILLING_DATABASE_URL` 后重新启动账单服务。

- **创建数据库会话或查询发票失败**
 - 可能原因：`BILLING_DATABASE_URL` 已设置，但数据库地址不可达、认证失败或数据库不可用。
 - 检查命令：
 ```bash
 python -c 'import os; print(os.environ["BILLING_DATABASE_URL"])'
 ```
 ```bash
 curl -i 'http://<账单服务地址>/api/invoices'
 ```
 - 处置动作：核对 `BILLING_DATABASE_URL` 指向的数据库地址与凭据，并确认数据库可连接后重试请求。

- **未指定状态时看不到草稿发票**
 - 可能原因：`GET /api/invoices` 的 `status` 参数默认值为 `issued`，因此省略该参数时仅按已开具状态过滤；代码未声明其他状态过滤行为。
 - 检查命令：
 ```bash
 curl -i 'http://<账单服务地址>/api/invoices?status=issued'
 curl -i 'http://<账单服务地址>/api/invoices?status=draft'
 ```
 - 处置动作：调用时显式传入所需 `status` 参数；需要查看草稿发票时传入 `status=draft`。

- **结算币种与预期不一致**
 - 可能原因：未设置 `BILLING_CURRENCY` 时默认使用 `CNY`；显式设置空字符串时不会触发默认值。发票模型的 `currency` 字段默认值同样为 `CNY`。
 - 检查命令：
 ```bash
 python -c 'import os; print(repr(os.environ.get("BILLING_CURRENCY")))'
 ```
 - 处置动作：在服务启动环境中显式设置正确的 `BILLING_CURRENCY`，然后重新启动服务。

- **支付密钥配置异常**
 - 可能原因：未设置 `STRIPE_KEY` 时，该配置项会取空字符串，不会阻止模块导入；所给代码中未展示其后续使用位置。
 - 检查命令：
 ```bash
 python -c 'import os; print("configured" if os.environ.get("STRIPE_KEY") else "missing")'
 ```
 - 处置动作：若对应环境要求使用支付密钥，则在服务启动环境中配置 `STRIPE_KEY` 后重新启动服务。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 配置读取点出处

第一个被识别的配置项是 `API_BASE`，读取位置如下——修改配置语义时先看这里：

<!-- src: web/src/api.ts:3-5 sha:d804d216 anchor:"const API_BASE = process.env.API_BASE || 'http://localhost:8080';" -->
