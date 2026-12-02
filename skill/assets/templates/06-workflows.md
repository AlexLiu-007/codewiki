# 端到端流程

> **读者**：所有人
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 关键流程

> 从端点与入口点事实出发，挑选最能解释系统的 3-5 条链路。

调用方通过 `POST /api/invoices/<id>` 请求开具发票。账单服务从数据库读取发票，仅允许状态为 `draft` 的发票进入开具流程；服务先将状态更新为 `issued` 并提交事务，再调用 `notify_gateway` 通知支付网关，最后返回序列化后的发票。已开具的发票会返回 HTTP 409，避免重复开具。

```mermaid
sequenceDiagram
 actor 调用方
 participant 账单服务 as 账单服务
 participant 数据库 as 发票数据库
 participant 支付网关 as 支付网关

 调用方->>账单服务: POST /api/invoices/{id}
 账单服务->>数据库: 按 id 查询发票
 数据库-->>账单服务: 发票记录

 alt 发票状态为 draft
 账单服务->>数据库: 更新 status 为 issued 并提交事务
 数据库-->>账单服务: 提交成功
 账单服务->>支付网关: notify_gateway(inv)
 账单服务-->>调用方: 返回序列化后的发票
 else 发票状态不是 draft
 账单服务-->>调用方: HTTP 409 invoice already issued
 end
```

发票列表通过 `GET /api/invoices` 查询；`status` 参数默认值为 `issued`，查询结果按指定状态过滤后返回。

```mermaid
sequenceDiagram
 actor 调用方
 participant 账单服务 as 账单服务
 participant 数据库 as 发票数据库

 调用方->>账单服务: GET /api/invoices?status=issued
 账单服务->>数据库: 按 status 查询发票
 数据库-->>账单服务: 发票记录列表
 账单服务-->>调用方: 返回序列化后的发票列表
```

<!-- src: services/billing/app.py:1-60 sha:010414b4 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

```mermaid
sequenceDiagram
```

1. **查询发票列表**

 调用方通过 `GET /api/invoices` 发起请求，Flask 路由从查询参数读取 `status`；未提供时只查询状态为 `issued` 的发票。路由创建数据库会话，按状态读取 `invoices` 表中的记录，逐条序列化后返回 JSON 响应。无论查询是否成功，代码都会在 `finally` 中关闭数据库会话。

 ```mermaid
 sequenceDiagram
 participant C as 调用方
 participant F as Flask 账单服务
 participant D as invoices 存储
 C->>F: GET /api/invoices?status=issued
 F->>D: 按 status 查询发票
 D-->>F: 发票记录
 F-->>C: JSON 发票列表
 ```

2. **开具草稿发票并通知支付网关**

 调用方通过 `POST /api/invoices/<id>` 请求开具指定发票。账单服务按主键读取发票；只有状态为 `draft` 的发票可以继续处理，否则返回 HTTP 409 和 `invoice already issued`。通过校验后，服务先将状态更新为 `issued` 并提交数据库事务，再调用 `notify_gateway(inv)` 通知支付网关，最后返回序列化后的发票。

 ```mermaid
 sequenceDiagram
 participant C as 调用方
 participant F as Flask 账单服务
 participant D as invoices 存储
 participant G as 第三方支付网关
 C->>F: POST /api/invoices/<id>
 F->>D: 查询指定发票
 D-->>F: 发票记录
 F->>D: status=draft → issued，并提交事务
 F->>G: notify_gateway(inv)
 G-->>F: 网关通知结果
 F-->>C: JSON 发票
 ```

 数据库提交发生在网关通知之前，因此网关通知失败时，已提交的事务不会在当前代码中被回滚。片段中未展示 `notify_gateway` 的具体实现，也没有可确认的自动重试或补偿逻辑。

3. **触发方式与异步任务**

 已展示的两个流程均由 HTTP 请求同步触发：查询接口读取列表，开具接口执行数据库校验、状态提交和网关通知。当前片段中没有消息队列消费者、定时器、后台任务注册或重试调度代码，因此无法从现有证据确认额外的异步流程、执行周期或失败重试策略。

4. **外部集成与数据存储**

 发票数据通过 SQLAlchemy 持久化到由 `BILLING_DATABASE_URL` 指定的数据库，表名为 `invoices`；主要字段包括订单、客户、金额、币种、状态和创建时间。结算币种来自 `BILLING_CURRENCY` 环境变量，未配置时使用 `CNY`。

 支付侧通过 `STRIPE_KEY` 环境变量提供网关凭证，并由 `notify_gateway` 发起通知。代码片段只呈现了通知调用点，没有展示第三方接口地址、请求字段、响应格式、超时设置、幂等标识或降级路径；当前可确认的降级行为仅限于开具接口在发票状态不是 `draft` 时拒绝重复开具并返回 HTTP 409。

<!-- src: services/billing/app.py:1-1 sha:3f62c538 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

<!-- src: services/billing/app.py:1-60 sha:010414b4 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 异步与定时任务

| 任务 | 位置 | 触发方式 | 重试策略 |
|---|---|---|---|
| `reconcile_daily` | `services/billing/reconcile.py:30` | | |

## 外部集成点

- **Stripe 第三方支付流水**：账单服务以“汇总订单并对账第三方支付流水”为职责，并引入 `requests` 发起 HTTP 调用；Stripe 凭据通过 `STRIPE_KEY` 环境变量读取，未配置时取空字符串，结算币种通过 `BILLING_CURRENCY` 配置，默认值为 `CNY`。 当前代码未定义 Stripe API 的具体地址、鉴权请求头、请求与响应字段、超时时间、重试次数或降级方式，因此可确认的契约仅限于环境变量名称及账单服务与支付流水对账之间的职责边界。
- **发票数据存储**：账单服务通过 `BILLING_DATABASE_URL` 获取数据库连接地址，使用 SQLAlchemy 访问 `invoices` 表；表记录发票标识、订单标识、客户、金额、币种、状态和创建时间，其中订单标识与客户不能为空，金额使用精度为 14、标度为 0 的数值类型，状态默认值为 `draft`。 代码片段未包含数据库连接失败、查询异常或事务回滚处理。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->
