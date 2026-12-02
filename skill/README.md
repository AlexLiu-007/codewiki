# codewiki

从代码生成**可校验**的项目文档。

## 为什么不是又一个「AI 生成 wiki」

LLM 一次性生成项目文档很容易，难的是**三个月后这份文档还对不对**。

常见的失败模式是：文档生成那天很准确，之后代码改了，文档没改，而且没人知道
从哪一段开始错的。读者被错误文档误导一次之后，就再也不看文档了。

codewiki 的对策是把文档拆成两层：

```
事实层  facts.json    确定性抽取，可随时从代码重建，零猜测
   ↓
叙述层  docs/*.md     人或模型撰写，每条论断挂可机器校验的出处
   ↓
校验层  verify        重新计算出处哈希，检出漂移与过期
```

关键在于**出处标记**：

```
<!-- src: services/order/main.go:14-19 sha:f68d431e anchor:"type Order struct {" -->
```

- `sha` 是引用**片段**的哈希，不是全文哈希 —— 文件别处改动不会误报。
- `anchor` 是片段首行的文本指纹 —— 用来区分「内容变了」和「内容只是挪了位置」。

`verify` 因此能给出四种精确判定：

| 状态 | 含义 | 处置 |
|---|---|---|
| `ok` | 代码段与文档记录一致 | 无需动作 |
| `line-drift` | 内容没变，行号移动了 | `verify -fix` 自动修正 |
| `stale` | 被引用的代码真的变了 | **必须人看**，重写对应段落 |
| `missing-file` | 文件被删或改名 | 更新引用或删除该段 |

前两种可以自动化，后两种必须人工判断。这个分界是刻意划的：工具不该替你决定
改了代码之后文档该怎么讲。

## 快速开始

```bash
codewiki generate -root .          # 一条命令：抽取事实 + 生成 + 校验
codewiki generate -root . -enrich  # 再加 LLM 补全
codewiki serve -root .             # 本地浏览：导航 + 搜索 + Mermaid + 明暗主题
```

文档目录可以任意指定，位置会被记住，后续命令自动跟随：

```bash
codewiki generate -root . -out docs   # 放到仓库根目录的 docs/
```

需要分步控制时，底层两条随时可用（CI 缓存 facts、或只补某一环节）：

```bash
codewiki scan    -root .   # 只重建 facts.json
codewiki outline -root .   # 只重建文档骨架
codewiki verify  -root .   # 单独卡点
```

## enrich 的三个硬约束

让模型写文档很容易，难的是不让它胡说。`enrich` 的做法：

1. **只改含 TODO 的段落** —— 文档头、人工内容、表格一个字不动。
2. **模型只能引用编号代码片段** —— 它写 `[S1]`，程序还原成真实 `src:` 标记。
   模型没机会编行号，**AI 写的内容同样受 `verify` 约束**。
3. **成品无痕迹** —— 文档里不写 AI 标记、不写 TODO；处理状态记在 `.codewiki/enriched.json`。

实测：47 个段落补全后，95 处出处全部通过 `verify`。


## 关于 TODO

骨架生成后文档里会有 `TODO`，但只覆盖**代码里根本没有的信息**：

| 自动填实（机械推导） | 留给人工（需要判断） |
|---|---|
| 函数签名、参数表、返回值 | 业务语义、为什么这样设计 |
| struct 字段、interface 方法集 | 选型理由与放弃的方案 |
| 调用关系、变更影响 | 鉴权策略 |
| DDL 的类型/约束/默认值 | 错误码的业务含义 |
| 配置项的缺失后果 | 部署拓扑与副本数 |
| 端点处理器与状态码 | 限流、SLA |
| 测试覆盖盲区 | 踩坑经验 |
| 并发线索、错误处理位置 | 选型理由 |
| 热点文件、日志与健康检查端点 | SLA、团队约定 |

实测一个 542 行的多语言仓库：初始 122 处 `TODO` → 骨架填实后 63 处 → `enrich` 后 12 处
（剩下的全是标题级占位与文档头说明）。


## 十类文档

业务说明 · 架构总览 · 详细设计 · 数据模型 · 接口参考 · 端到端流程 ·
运维与配置 · 质量与风险 · 变更影响 · 入门导览

每类都有明确的读者和必答问题，详见 `SKILL.md` 与 `references/writing-guide.md`。

## 抽取能力

**语言**：Go、Python、TypeScript/JavaScript、Rust、Java、Kotlin、C#、PHP、Ruby、Swift
等 25+ 种（符号级）；SQL、YAML、TOML、Markdown 等作为事实来源。

**框架路由**：net/http、gin/echo、Flask、FastAPI、Express/Koa、Spring、axum、actix。

**依赖清单**：go.mod、package.json、requirements.txt、pyproject.toml、Cargo.toml、pom.xml。

**数据模型**：SQL DDL、SQLAlchemy、Go struct tag（gorm/db）、Prisma。

**git**：提交历史、热点文件（churn）、最后改动时间。无 git 时优雅降级。

## 已知限制

诚实列出，遇到时请告诉用户，不要假装文档完整：

- 抽取是**启发式**，不是 AST 解析。罕见语法会漏。
- **服务间调用（HTTP/gRPC/消息）不会出现在模块依赖图里** —— import 图只反映代码级依赖。
- Go 匿名 handler 若把方法判断写在另一个函数里，会标成 `ANY`。
- 生成的骨架里，表格是事实，`TODO` 是待办。

## 构建

```bash
cd src
go build -o ../bin/codewiki.exe .                                  # Windows
GOOS=linux  GOARCH=amd64 go build -o ../bin/codewiki-linux-amd64 . # Linux
GOOS=darwin GOARCH=arm64 go build -o ../bin/codewiki-darwin-arm64 .# macOS
```

纯标准库，无第三方依赖，`CGO_ENABLED=0` 即可静态编译。
