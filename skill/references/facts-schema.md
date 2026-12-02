# facts.json 字段说明

`codewiki scan` 的产物，schema 版本 1。设计约束：**每个字段都必须能从磁盘上的代码
确定性重建**，不含任何模型推断或猜测。这也是它可以被当作校验基准的原因。

顶层结构：

```json
{
  "schema": 1,
  "tool": "codewiki/1.0.0",
  "generated_at": "2026-12-02T08:15:00Z",
  "root": "D:/repo",
  "git": {...},
  "stats": {...},
  "files": [...],
  "modules": [...],
  "symbols": [...],
  "routes": [...],
  "config": [...],
  "tables": [...],
  "deps": [...],
  "entrypoints": [...],
  "skipped_manifests": [...]
}
```

## git

```json
{
  "available": true,
  "head": "8069ff9",
  "branch": "main",
  "commits_scanned": 5,
  "first_commit_at": "2026-11-01T10:00:00+08:00",
  "last_commit_at": "2026-12-02T08:00:00+08:00",
  "working_tree_dirty": false
}
```

`available: false` 表示不是 git 仓库或未安装 git。此时变更影响文档必须标注「无历史数据」，
不能编造热点文件。

## stats

```json
{"files": 15, "lines": 542,
 "by_language": [{"language": "Go", "files": 6, "lines": 320, "code_lines": 210}]}
```

`code_lines` 排除了空行与纯注释行，更能反映真实规模。`by_language` 按 `code_lines` 降序。

## files[]

```json
{
  "path": "services/order/main.go",
  "language": "Go",
  "lines": 92,
  "code_lines": 71,
  "bytes": 2194,
  "sha": "a1b2c3d4e5f6a7b8",
  "churn": 3,
  "last_commit_at": "2026-12-01T12:00:00+08:00",
  "module": "services/order"
}
```

- `sha` —— **全文** SHA-256 的前 16 位。用于判断文件整体是否变动。
  注意出处标记里的 sha 是**片段**哈希，两者不是一回事。
- `churn` —— git 历史中该文件出现的提交次数。0 表示从未提交（新文件）或不可用。
- `module` —— 见下方模块划分规则。

## modules[]

```json
{
  "name": "services/order",
  "files": 3,
  "lines": 210,
  "languages": ["Go"],
  "external_imports": ["github.com/lib/pq"],
  "depends_on_modules": ["shared"]
}
```

**模块划分规则**：取路径第一段；但若第一段是聚合壳目录（`src`、`services`、`packages`、
`apps`、`internal`、`cmd`、`lib` 等），则下钻到第二段。所以 `services/order/main.go`
属于 `services/order` 而不是 `services`。根目录文件归入 `(root)`。

`depends_on_modules` 由 import **解析成真实文件路径**后比对得出，不是字符串匹配。
`external_imports` 来自各模块的依赖清单（仅 runtime 作用域）。

**重要限制**：这里只有代码级依赖。HTTP/gRPC/消息队列的调用关系不会出现。

## symbols[]

```json
{
  "path": "services/order/main.go",
  "kind": "struct",
  "name": "Order",
  "receiver": "",
  "line": 14,
  "end": 19,
  "exported": true,
  "doc": "Order 表示一笔客户订单。金额以分为单位存储，避免浮点误差。",
  "module": "services/order",
  "signature": "type Order struct",
  "params": [{"name": "o", "type": "Order"}],
  "returns": ["error"],
  "fields": ["ID string", "Customer string", "Amount int64", "Status string"],
  "extends": [],
  "calls": ["Valid", "Create"]
}
```

- `kind` —— `function` | `method` | `struct` | `interface` | `class` | `type` | `const` | `var` | `impl`
- `line`/`end` —— 1-based，含两端。`end` 由括号配平（跳过字符串与注释里的括号）或缩进边界得出，可直接用于出处标记。
- `receiver` —— Go 方法接收者/关联类型名，其他语言为空。
- `exported` —— Go 按首字母大写判断；其他语言用「非下划线开头」近似。
- `doc` —— 声明上方紧邻的注释，最多 200 字符。

以下字段是 v1.1 新增，目的是让文档能**直接呈现签名与参数表**，而不是留 TODO：

- `signature` —— 去掉函数体的签名行。
- `params` —— 参数名与类型。Go 支持合并声明（`a, b string`），已正确展开；方法会跳过接收者括号。
- `returns` —— 返回类型列表。
- `fields` —— struct/class 的成员（Go 去掉了 tag，保留类型）。
- `extends` —— interface 的方法签名集。
- `calls` —— 函数体内调用到的**已知符号**（仅限本仓内出现过的名字）。

这些都是语法层面的机械切分，不推断语义。解析不出来就留空，不编造。

## routes[]

```json
{
  "method": "POST",
  "path": "/api/invoices/{id}",
  "framework": "flask",
  "handler": "issue_invoice",
  "file": "services/billing/app.py",
  "line": 48,
  "module": "services/billing"
}
```

- `framework` —— `net/http` | `flask` | `fastapi` | `express` | `spring` | `axum` | `actix` | `http-router`
- 路径占位符已归一：`<id>` / `:id` / `<int:id>` 都变成 `{id}`。
- `method` 为 `ANY` 表示未在注册处声明方法。Go 的 net/http 会尝试从 handler 体
  推断（`r.Method == http.MethodGet`），推断不出就是 `ANY`。
- 同一路径不同方法在不同服务里出现是正常的，**不要按路径去重跨服务**。

## config[]

```json
{
  "name": "ORDER_DB_DSN",
  "source": "env",
  "file": "services/order/main.go",
  "line": 28,
  "default": "",
  "required_hint": false,
  "module": "services/order"
}
```

- `source` —— `env`（代码读取）| `envfile`（`.env*` 声明）| `k8s`（YAML 里的 env name）
- 同一变量在多处出现时，**优先保留代码读取位置**，并把 envfile 里的默认值合并过来。
  因为「谁在用」比「在哪声明」更重要。
- `default` 若命中敏感词特征（secret/token/password 等）会被替换为 `<redacted>`，
  避免把密钥写进文档产物。

「缺失后果」不在 facts 里：它是 `outline` 阶段在生成文档时动态推断的（看读取点之后
是否有 `log.Fatal`/`raise`/`os.environ[...]` 等）。这样做是因为它依赖上下文代码，
放在 facts 里会变成一份需要同步维护的冗余数据。

## tables[]

```json
{
  "name": "orders",
  "source": "sql",
  "file": "db/schema.sql",
  "line": 2,
  "columns": ["id", "customer", "amount_cents", "status", "created_at"],
  "module": "db"
}
```

- `source` —— `sql`（CREATE TABLE）| `sql-alter`（ALTER TABLE，无字段）|
  `orm`（SQLAlchemy `__tablename__`）| `struct`（带 gorm/db tag 的 Go struct）| `prisma`
- 同名表去重时**保留字段最多的那个**，并合并其余来源的字段。这样一个 ALTER 迁移
  不会把完整的 CREATE TABLE 挤掉。
- Go struct 推出的表名会做单数→复数猜测（`Order` → `orders`），以便与 SQL 对齐。

## deps[]

```json
{
  "ecosystem": "pypi",
  "manifest": "services/billing/requirements.txt",
  "module": "services/billing",
  "deps": [{"name": "flask", "version": "3.0.3", "scope": "runtime"}]
}
```

- `ecosystem` —— `go` | `npm` | `pypi` | `crates` | `maven`
- `scope` —— `runtime` | `dev` | `test` | `indirect`
- 支持 `go.mod`、`package.json`、`requirements.txt`、`pyproject.toml`、`Cargo.toml`、`pom.xml`。
  解析失败不致命，该清单会被跳过。

## entrypoints[]

```json
{"file": "services/billing/reconcile.py", "symbol": "reconcile_daily",
 "kind": "worker", "module": "services/billing", "line": 30}
```

- `kind` —— `cli`（main 函数）| `worker`（名字含 reconcile/cron/worker/scheduler 等）|
  `test-suite`（测试文件里的函数）
- worker 识别基于**词形**而非子串，`test_reconcile` 不会被误判。

## skipped_manifests

扫描中读不到或被主动跳过的路径。非空时应当在文档里说明「这部分事实不完整」，
而不是当作该代码不存在。

## 与出处标记的关系

`verify` 用一个独立的片段哈希，不复用 `files[].sha`。原因是：

- 用全文哈希 → 文件任意位置改动都会让所有引用报警，噪声大到没人看。
- 用片段哈希 → 只有被引用的那段真变了才报警，这才是有效信号。

`anchor` 字段（片段首行文本）用于区分「内容变了」和「内容只是挪了位置」：
用 anchor 在文件里重新找到哈希相同的块，说明是后者，可以自动修正行号。
