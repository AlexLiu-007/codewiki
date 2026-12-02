# 订单系统（示例）

一个用于演示文档生成的最小订单系统，包含三个可独立部署的组件：

- `services/order` — Go 编写的订单服务，对外提供订单查询与创建接口。
- `services/billing` — Python 编写的账单服务，负责开票与每日对账。
- `web` — TypeScript 网关，把前端请求转发到订单服务。

金额一律以「分」为单位存整数，避免浮点误差。

## 快速开始

```bash
cp .env.example .env
# 启动订单服务
cd services/order && go run .
```

## 目录

| 目录 | 说明 |
|---|---|
| `services/order` | 订单服务（Go） |
| `services/billing` | 账单服务（Python） |
| `web` | 前端网关（TypeScript） |
| `db` | schema 与迁移脚本 |
| `tests` | 端到端测试 |
