# 接口参考

> **读者**：前端、外部集成方、测试
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 端点总表

| 方法 | 路径 | 框架 | 处理器 | 定义位置 |
|---|---|---|---|---|
| GET | `/api/invoices` | flask | `list_invoices` | `services/billing/app.py:36` |
| POST | `/api/invoices/{id}` | flask | `issue_invoice` | `services/billing/app.py:48` |
| GET | `/api/orders` | net/http | `—` | `services/order/main.go:43` |
| ANY | `/api/orders/create` | net/http | `—` | `services/order/main.go:56` |
| POST | `/api/orders` | express | `—` | `web/src/api.ts:22` |

## 端点详情

### GET `/api/invoices`

- 处理器：`list_invoices`
- 实现框架：Flask
- 请求方法与路径：`GET /api/invoices`
- 说明：按状态过滤发票列表，默认只返回状态为 `issued` 的发票
- 签名：`def list_invoices:`
- 入参：查询参数 `status`，类型为字符串，可选；未提供时取值为 `issued`，提供时按该值精确过滤发票状态
- 出参：成功时返回 HTTP 200，响应体为 JSON 数组；数组元素由查询结果中的发票逐条调用 `serialize` 生成
- 错误码：处理器未定义业务错误码或结构化错误响应；数据库查询异常未被转换为自定义错误响应，而是在关闭数据库会话后交由 Flask 处理
- 鉴权：处理器未设置鉴权装饰器，也未执行权限检查；调用方无需在该处理器中提供权限声明
- 分页：该端点使用 `.all` 返回全部匹配记录，未实现分页参数或分页响应结构
- 限流：所给处理器及模块片段未配置限流机制
- 幂等键：该端点未读取或处理幂等键

<!-- src: services/billing/app.py:36-37 sha:18428448 anchor:"@app.route('/api/invoices', methods=['GET'])" -->

<!-- src: services/billing/app.py:1-60 sha:010414b4 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->
<!-- src: services/billing/app.py:37-45 sha:c2b1fb17 anchor:"def list_invoices():" -->
<!-- src: services/billing/app.py:36-51 sha:89d57ba3 anchor:"@app.route('/api/invoices', methods=['GET'])" -->

### POST `/api/invoices/{id}`

- 处理器：`issue_invoice`
- 实现框架：Flask
- 方法与路径：`POST /api/invoices/<id>`
- 说明：将草稿发票状态更新为 `issued`，提交数据库事务后通知支付网关，并返回序列化后的发票对象
- 签名：`def issue_invoice(id):`
- 入参：`id`，从路径参数获取，用于查询对应的发票记录
- 出参：成功时返回 `jsonify(serialize(inv))`；发票记录字段包括 `id`、`order_id`、`customer`、`amount_cents`、`currency`、`status` 和 `created_at`
- 错误码：`409`，当发票状态不是 `draft` 时返回 `{"error": "invoice already issued"}`
- 鉴权：所给代码未包含该端点的鉴权配置或权限检查逻辑
- 限流、分页与幂等键：所给代码未定义相关处理逻辑

<!-- src: services/billing/app.py:48-49 sha:591f2e7d anchor:"@app.route('/api/invoices/<id>', methods=['POST'])" -->

<!-- src: services/billing/app.py:22-33 sha:1eed0369 anchor:"class Invoice(Base):" -->
<!-- src: services/billing/app.py:49-61 sha:8a29cc45 anchor:"def issue_invoice(id):" -->

### GET `/api/orders`

- 处理器：`（内联函数）`（`services/order/main.go:43`）
- 实现框架：net/http
- 方法与路径：GET `/api/orders`；处理器对非 GET 请求进行方法校验
- 入参：所给处理器片段未展示查询参数或请求体解析；前端调用该路径时未传递参数
- 出参：订单对象，字段为 `id`、`customer`、`amount_cents`、`status`；其中 `amount_cents` 表示以分为单位的金额
- 状态码：500 (InternalServerError)、400 (BadRequest)、422 (UnprocessableEntity)、201 (Created)、200 (OK)
- 鉴权：所给处理器片段未展示鉴权逻辑或权限校验
- 限流、分页、幂等键：所给代码片段未展示相关约定；前端调用未提供分页参数或幂等键

<!-- src: services/order/main.go:43-44 sha:97cff808 anchor:"http.HandleFunc('/api/orders', func(w http.ResponseWriter, r *http.Request) {" -->

<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->
<!-- src: web/src/api.ts:32-32 sha:4f1c672c anchor:"const resp = await fetch(`${API_BASE}/api/orders`);" -->

### ANY `/api/orders/create`

- 处理器：`handleCreate(st)`（`services/order/main.go:56-57`）
- 实现框架：net/http
- 路径：`/api/orders/create`
- 方法：仅支持 `POST`；其他方法返回 `405 Method Not Allowed`，响应文本为 `method not allowed`
- 入参：请求对象包含 `id`、`customer`、`amount_cents`、`status` 字段，分别映射为 JSON 字段 `id`、`customer`、`amount_cents`、`status`；`id` 不能为空，否则返回错误 `order id is required`；金额必须为正，否则属于非法请求
- 出参：订单对象包含 `id`、`customer`、`amount_cents`、`status` 字段
- 状态码：400 (BadRequest)、422 (UnprocessableEntity)、500 (InternalServerError)、201 (Created)、200 (OK)
- 鉴权：所提供的 `handleCreate` 代码仅包含 HTTP 方法校验和订单对象解析，未包含鉴权逻辑或权限声明，无法据此确定所需权限
- 分页、限流、幂等键：所提供的端点代码未声明分页参数、限流规则或幂等键约定

<!-- src: services/order/main.go:56-57 sha:304c8438 anchor:"http.HandleFunc('/api/orders/create', handleCreate(st))" -->
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
<!-- src: services/order/store.go:29-38 sha:f6c50d5d anchor:"func (s *sqlStore) Create(o main.Order) error {" -->
<!-- src: web/src/api.ts:5-10 sha:dd712c8c anchor:"export interface Order {" -->
<!-- src: services/order/main.go:56-71 sha:4bd6795f anchor:"http.HandleFunc('/api/orders/create', handleCreate(st))" -->

### POST `/api/orders`

- 处理器：`（内联函数）`（`web/src/api.ts:22`）
- 实现框架：Express；使用 `express.json` 解析 JSON 请求体
- 请求：POST `/api/orders`，请求体为 JSON 对象，包含 `customer` 与 `amount_cents`
- 入参校验：`customer` 必须为非空值，`amount_cents` 必须是大于 `0` 的数字
- 成功响应：HTTP `201`，响应体为 `{ "ok": true }`
- 参数校验失败：HTTP `422`，响应体为 `{ "error": "invalid order" }`；触发条件为 `customer` 为空，或 `amount_cents` 不是数字，或 `amount_cents` 小于等于 `0`
- 鉴权：该端点未配置鉴权中间件或权限检查
- 限流、分页与幂等：该端点未实现限流、分页或幂等键处理

<!-- src: web/src/api.ts:22-23 sha:b940f4fd anchor:"app.post('/api/orders', async (req, res) => {" -->

<!-- src: web/src/api.ts:1-56 sha:ea0aac65 anchor:"import express from 'express';" -->
<!-- src: web/src/api.ts:12-12 sha:0ba021d5 anchor:"const app = express();" -->

## 错误码汇总

> 状态码从各 handler 代码抽取。具体含义与触发条件需要结合业务语义补充。

| 状态码 | 端点 | 触发位置 |
|---|---|---|
| `500 (InternalServerError)` | /api/orders | `services/order/main.go:43` |
| `400 (BadRequest)` | /api/orders | `services/order/main.go:43` |
| `422 (UnprocessableEntity)` | /api/orders | `services/order/main.go:43` |
| `201 (Created)` | /api/orders | `services/order/main.go:43` |
| `200 (OK)` | /api/orders | `services/order/main.go:43` |
| `400 (BadRequest)` | /api/orders/create | `services/order/main.go:56` |
| `422 (UnprocessableEntity)` | /api/orders/create | `services/order/main.go:56` |
| `500 (InternalServerError)` | /api/orders/create | `services/order/main.go:56` |
| `201 (Created)` | /api/orders/create | `services/order/main.go:56` |
| `200 (OK)` | /api/orders/create | `services/order/main.go:56` |

> 上表是「代码里确实会返回哪些码」，具体在什么条件下返回、客户端怎么应对，需要人补。
