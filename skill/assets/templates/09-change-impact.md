# 变更影响分析

> **读者**：要改代码的人
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 热点文件

| 文件 | 提交次数 | 最后改动 | 行数 |
|---|---:|---|---:|
| `services/order/main.go` | 3 | 2026-12-02 | 97 |
| `services/billing/requirements.txt` | 1 | 2026-12-02 | 4 |
| `README.md` | 1 | 2026-12-02 | 27 |
| `db/schema.sql` | 1 | 2026-12-02 | 20 |
| `services/billing/app.py` | 1 | 2026-12-02 | 88 |
| `services/billing/reconcile.py` | 1 | 2026-12-02 | 57 |
| `.env.example` | 1 | 2026-12-02 | 16 |
| `services/order/go.mod` | 1 | 2026-12-02 | 9 |
| `db/migrations/001_add_order_status.sql` | 1 | 2026-12-02 | 3 |
| `services/order/store.go` | 1 | 2026-12-02 | 65 |
| `shared/go.mod` | 1 | 2026-12-02 | 3 |
| `shared/money/money.go` | 1 | 2026-12-02 | 54 |
| `tests/test_order.py` | 1 | 2026-12-02 | 24 |
| `web/package.json` | 1 | 2026-12-02 | 20 |
| `web/src/api.ts` | 1 | 2026-12-02 | 55 |

> 提交频繁 + 行数大 = 改动风险高。这类文件改之前先读它的调用方。

## 反查表：改什么会波及谁

### 改数据表

| 表 | 定义 | 可能的受影响模块 |
|---|---|---|
| `invoices` | `db/schema.sql:10` | db |
| `orders` | `db/schema.sql:2` | db |

### 改端点

| 端点 | 处理器位置 |
|---|---|
| GET `/api/invoices` | `services/billing/app.py:36` |
| POST `/api/invoices/{id}` | `services/billing/app.py:48` |
| GET `/api/orders` | `services/order/main.go:43` |
| ANY `/api/orders/create` | `services/order/main.go:56` |
| POST `/api/orders` | `web/src/api.ts:22` |

### 改配置

| 配置 | 读取点 |
|---|---|
| `API_BASE` | `web/src/api.ts:3` |
| `BILLING_CURRENCY` | `services/billing/app.py:16` |
| `BILLING_DATABASE_URL` | `services/billing/app.py:13` |
| `BILLING_PORT` | `services/billing/app.py:88` |
| `NODE_ENV` | `web/src/api.ts:50` |
| `ORDER_DB_DSN` | `services/order/main.go:29` |
| `ORDER_PORT` | `services/order/main.go:33` |
| `RECONCILE_TOLERANCE_CENTS` | `services/billing/reconcile.py:14` |
| `STRIPE_KEY` | `services/billing/app.py:14` |
| `WEB_PORT` | `web/src/api.ts:51` |

## 变更 checklist

### 新增端点

- [ ] 注册路由
- [ ] 补接口参考文档与错误码
- [ ] 补鉴权
- [ ] 补测试
- [ ] 更新端到端流程

### 新增配置项

- [ ] 加读取代码
- [ ] 更新 `.env.example`
- [ ] 更新配置矩阵（含缺失后果）
- [ ] 更新部署清单

### 新增数据表

- [ ] 写迁移（可回滚）
- [ ] 更新数据模型与 ER 图
- [ ] 更新变更影响反查表

## 最热点文件出处

`services/order/main.go` 历史提交 3 次，改动前先读它的调用方：

<!-- src: services/order/main.go:1-5 sha:59585dd1 anchor:"package main" -->
