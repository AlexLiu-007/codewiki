# 入门导览

> **读者**：第一天上班的人
>
> **状态**：由代码事实生成，每条论断附出处。

---

## 5 分钟跑起来

- 安装运行依赖：代码直接使用 Flask、Requests、SQLAlchemy、Flask-SQLAlchemy 和 Flask-Migrate。

 ```bash
 python -m pip install Flask Requests Flask-SQLAlchemy Flask-Migrate
 ```

- 配置环境变量：`BILLING_DATABASE_URL` 是必需配置；`STRIPE_KEY` 未设置时为空字符串；`BILLING_CURRENCY` 未设置时默认使用 `CNY`。

 ```bash
 export BILLING_DATABASE_URL='<数据库连接串>'
 export STRIPE_KEY='<第三方支付密钥>'
 export BILLING_CURRENCY='CNY'
 ```

- 启动账单服务：

 ```bash
 cd services/billing
 python -m flask --app app run --port 5000
 ```

- 验证服务：请求发票列表端点；不传 `status` 时按 `issued` 过滤，成功时返回 HTTP 200。

 ```bash
 curl -i 'http://127.0.0.1:5000/api/invoices'
 ```

- 验证指定状态：

 ```bash
 curl -i 'http://127.0.0.1:5000/api/invoices?status=draft'
 ```

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

启动前必须设置 `BILLING_DATABASE_URL`，因为应用创建数据库引擎时会直接读取该环境变量；`STRIPE_KEY` 可选，未设置时为空字符串；账单币种未设置时默认为 `CNY`。

启动成功的标志是 Flask 应用能够响应 `GET /api/invoices` 请求。该接口默认按 `status=issued` 查询发票列表，并使用数据库会话完成查询。 端口由实际启动命令或运行环境决定，代码中没有固定端口；代码中也没有定义可用于判断启动成功的特定日志行，因此不要依赖某一行日志确认服务已就绪。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 阅读路线

按依赖顺序读，先看被依赖的：

1. `services/billing` → 从 `services/billing/app.py` 读起
2. `services/order` → 从 `services/order/go.mod` 读起
3. `(root)` → 从 `.env.example` 读起
4. `db` → 从 `db/migrations/001_add_order_status.sql` 读起
5. `web` → 从 `web/src/api.ts` 读起
6. `tests` → 从 `tests/test_order.py` 读起
7. `shared` → 从 `shared/go.mod` 读起

## 常见任务

### 加一个字段

- 在 `Invoice` 模型中新增字段，使用 SQLAlchemy 的 `Column` 定义；字段类型按业务含义选择，例如 `String`、`Integer`、`Numeric` 或 `DateTime`。
- 字段约束要同时明确：是否允许为空、是否有默认值、是否需要建立索引。例如：

 ```python
 tax_amount_cents = Column(Numeric(14, 0), nullable=False, default=0)
 ```

- 对字符串字段设置长度，对金额字段使用与 `amount_cents` 一致的 `Numeric(14, 0)` 类型；字段命名应与现有字段保持一致，例如使用 `_cents` 表示以分为单位的金额。
- 如果字段需要默认值，使用 `default`；如果字段允许为空，使用 `nullable=True`；如果字段必须填写，使用 `nullable=False`。
- 新增字段后，检查发票创建、数据库写入以及列表接口返回结果，确认新字段能够正常保存和读取。`list_invoices` 当前通过 `GET /api/invoices` 返回发票列表，状态参数默认值为 `issued`。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

### 加一个端点

- 在 `services/billing/app.py` 中定义端点，沿用现有 `@app.route(...)` 装饰器；查询类接口使用 `methods=["GET"]`。
- 在路由函数中通过 `request.args` 读取查询参数。现有 `/api/invoices` 默认读取 `status`，未传时使用 `issued`；新增端点也应明确参数的默认值。
- 使用 `Session` 获取数据库会话，再通过 `Invoice` 模型访问数据；`Invoice` 对应 `invoices` 表，可使用 `id`、`order_id`、`customer`、`amount_cents`、`currency`、`status` 和 `created_at` 等字段。
- 使用 `jsonify` 返回 JSON 响应；处理结果应明确区分“查到数据”和“未查到数据”，不要让函数隐式返回 `None`。
- 数据库连接来自 `BILLING_DATABASE_URL` 环境变量，结算币种来自 `BILLING_CURRENCY`，默认值为 `CNY`；启动前需确保 `BILLING_DATABASE_URL` 已设置，否则模块导入时读取环境变量会失败。
- 验证端点时，发送对应的 HTTP 请求，并确认响应为 JSON，且返回内容与 `Invoice` 字段一致；列表端点的状态参数应分别测试“显式传入”和“省略”两种情况，因为省略时默认按 `issued` 过滤。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

### 加一个配置项

- 在 `services/billing/app.py` 中为配置项定义环境变量名和默认值。账单服务当前使用 `BILLING_CURRENCY`，默认值为 `CNY`；读取方式是 `os.environ.get("BILLING_CURRENCY", "CNY")`。
- 需要区分必填配置和可选配置：`BILLING_DATABASE_URL` 通过 `os.environ["BILLING_DATABASE_URL"]` 读取，未设置时导入应用会失败；`BILLING_CURRENCY` 未设置时会回退到 `CNY`。
- 在服务启动前设置环境变量。例如启动账单服务前执行：

 ```bash
 export BILLING_CURRENCY=CNY
 export BILLING_DATABASE_URL='你的数据库连接串'
 ```

- 配置项在模块加载时读取为常量，因此修改环境变量后需要重新启动账单服务，才能让新的配置值生效。
- 新增配置项时，按现有模式在 `services/billing/app.py` 的导入区域添加 `os.environ.get("NEW_CONFIG_NAME", "默认值")`，再到实际使用该配置的业务代码中引用这个常量。
- 验证配置是否生效时，先确认服务能够成功启动，再通过对应接口或业务结果检查配置产生的影响；当前代码中 `/api/invoices` 是账单列表接口，默认可按 `issued` 状态过滤。

<!-- src: services/billing/app.py:1-40 sha:18ec7a33 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->

## 踩坑清单


## 起点代码

建议从 `services/billing/app.py`（模块 `services/billing`）开始，此处是它的开头：

<!-- src: services/billing/app.py:1-5 sha:85f78701 anchor:"'''账单服务：把订单汇总成发票，并对账第三方支付流水。'''" -->
