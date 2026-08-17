# 本质评测环境说明

## 项目

- 项目编号：`hwj-macgo-0002`
- 项目名称：果蔬催熟批次调度服务
- 项目说明：管理果蔬原料组批、催熟阶段、成熟度抽检和调度风险的 Go HTTP 服务

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-macgo-0002:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-macgo-0002:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-macgo-0002:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 果蔬催熟批次调度服务

本服务是一个基于标准库 HTTP 和线程安全内存存储的果蔬催熟批次调度系统。它管理原料批次、催熟库、环境方案、处理批次和成熟度抽检，支持原料入库、按品种与目标等级组批、执行升温、催熟、通风和出库阶段，并提供调度摘要和异常查询。

## 功能特性

- 原料入库、库房注册、环境方案注册
- 按品种与目标等级创建处理批次，自动检查库房容量与温湿度范围
- 阶段顺序推进（升温 → 催熟 → 通风 → 出库），抽检时间约束
- 连续抽检未达标自动延长当前阶段，不覆盖历史记录
- 取消批次完整恢复原料可用量与库房容量
- 调度摘要按优先级、延误和趋势排序
- 查询预计延误或成熟度异常的批次

## 目录结构

```
.
├── cmd/ripserver/main.go
├── internal
│   ├── domain         # 领域模型与仓储接口
│   ├── service        # 业务逻辑与调度规则
│   ├── storage        # 线程安全内存存储
│   └── httpapi        # HTTP JSON API
├── go.mod
└── README.md
```

## 运行

```bash
go run ./cmd/ripserver
```

默认监听 `:8080`。

## API 端点

- `POST /materials` - 原料入库
- `GET /materials` - 原料列表
- `POST /rooms` - 注册库房
- `GET /rooms` - 库房列表
- `POST /plans` - 注册环境方案
- `GET /plans` - 方案列表
- `POST /processing-batches` - 创建处理批次
- `GET /processing-batches` - 批次列表
- `POST /processing-batches/{id}/advance` - 推进阶段
- `POST /processing-batches/{id}/inspections` - 添加抽检
- `POST /processing-batches/{id}/cancel` - 取消批次
- `GET /processing-batches/summary` - 调度摘要
- `GET /processing-batches/query?anomaly=true&delay=true` - 异常/延误查询

## 测试

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

## 注意事项

- 存储为内存实现，重启数据丢失。
- 时钟可注入，便于测试。
