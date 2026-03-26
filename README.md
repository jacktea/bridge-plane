# DB Gateway

一个企业级 DB Gateway 平台，提供 Control Plane、分布式 Agent、SSH Bastion / 直连两种数据面转发方式，以及 Web UI、RBAC 和审计日志。当前版本面向通用 TCP 服务代理，而不再局限于数据库访问。

## 架构

```text
Browser -> Control Plane API -> Agent -> (SSH or Direct TCP) -> Target Service
```

系统分层：

- `cmd/server`: Control Plane，负责认证、RBAC、API、代理编排、审计
- `cmd/agent`: Data Plane Agent，负责注册、心跳、任务轮询、SSH/直连转发
- `internal/tunnel`: 本地监听 + SSH 或直连 TCP 双向转发
- `internal/agent`: Agent 注册、心跳、任务派发、任务回报
- `web`: React + Vite 前端

## 已实现能力

- JWT 登录与 `/api/login`、`/api/me`
- 基于角色的访问控制：`admin`、`dev`、`readonly`
- TCP 代理配置管理与启动/停止操作
- Agent 注册、心跳、轮询任务、执行 SSH 或直连模式 Tunnel
- 审计日志：登录、创建连接、启动连接、停止连接
- 离线 Agent 检测
- React Web UI：登录页、Dashboard、代理创建、Agent 管理、审计页
- Docker Compose 与基础 Kubernetes YAML

## 目录

```text
cmd/
  server/
  agent/
internal/
  api/
  auth/
  rbac/
  audit/
  manager/
  tunnel/
  ssh/
  proxy/
  agent/
  scheduler/
  store/
pkg/
  logger/
  retry/
  config/
  jwt/
web/
deploy/
```

## 快速启动

### 1. 启动 Control Plane

```bash
cp .env.example .env
go run ./cmd/server
```

也可以使用 Viper 配置文件：

```bash
mkdir -p config
cp config/server.yaml.example config/server.yaml
go run ./cmd/server
```

默认管理员账号：

- 用户名：`admin`
- 密码：`admin123`

### 2. 启动 Agent

```bash
DBGW_CONTROL_PLANE_URL=http://localhost:8080 \
DBGW_AGENT_BOOTSTRAP_TOKEN=agent-bootstrap-token \
DBGW_AGENT_ADVERTISE_ADDR=10.0.0.15 \
DBGW_AGENT_BIND_ADDR=0.0.0.0 \
DBGW_AGENT_NAME=local-agent \
go run ./cmd/agent
```

或者使用配置文件：

```bash
mkdir -p config
cp config/agent.yaml.example config/agent.yaml
go run ./cmd/agent
```

说明：

- `DBGW_AGENT_BIND_ADDR` 默认为 `0.0.0.0`，代理端口默认监听所有网卡
- `DBGW_AGENT_ADVERTISE_ADDR` 用于控制台生成建议访问地址，建议配置为客户端可达的服务器地址
- Viper 默认搜索 `./server.yaml`、`./agent.yaml`、`./config/server.yaml`、`./config/agent.yaml` 和 `/etc/db-gateway/`
- 也支持显式指定配置文件：`DBGW_SERVER_CONFIG_FILE=/path/to/server.yaml`、`DBGW_AGENT_CONFIG_FILE=/path/to/agent.yaml`
- 环境变量优先级高于配置文件，仍然可以覆盖文件中的同名配置

### 3. 启动 Web UI

```bash
cd web
npm install
npm run dev
```

默认访问：

- API: [http://localhost:8080](http://localhost:8080)
- Web UI: [http://localhost:5173](http://localhost:5173)

如果先执行 `npm run build`，服务端会自动尝试从 `web/dist` 提供静态页面。

## API 概览

### Auth

- `POST /api/login`
- `GET /api/me`

### User

- `POST /api/users`
- `GET /api/users`

### Connection

- `POST /api/connections`
- `GET /api/connections`
- `POST /api/connections/{id}/start`
- `POST /api/connections/{id}/stop`

### Agent

- `POST /api/agents/register`
- `POST /api/agents/heartbeat`
- `POST /api/agents/poll`
- `POST /api/agents/tasks/{id}/report`
- `GET /api/agents`

### Audit

- `GET /api/audit`

## 示例代理配置

### SSH 模式

```json
{
  "name": "finance-api-ssh",
  "transport": "tcp",
  "mode": "ssh",
  "agentId": "agt_xxx",
  "localPort": 0,
  "jump": {
    "host": "bastion.internal",
    "port": 22,
    "user": "dbgw",
    "authType": "password",
    "password": "secret"
  },
  "target": {
    "host": "10.0.0.25",
    "port": 8443,
    "label": "internal-api"
  }
}
```

### Direct 模式

```json
{
  "name": "ops-redis-direct",
  "transport": "tcp",
  "mode": "direct",
  "agentId": "agt_xxx",
  "localPort": 0,
  "target": {
    "host": "10.0.2.18",
    "port": 6379,
    "label": "redis"
  }
}
```

启动成功后，Agent 会返回随机本地端口，例如：

```text
127.0.0.1:18443
```

然后可以让客户端连接这个地址访问目标 TCP 服务。

Direct 模式要求：

- Agent 所在机器必须能直接访问目标服务
- 不需要填写 Jump / SSH Bastion 配置

连接启动后，控制台会显示两种地址：

- `Bind Address`：Agent 实际监听地址
- `Access Address`：基于 `AdvertiseAddr:<localPort>` 生成的建议访问地址

如果未配置 `DBGW_AGENT_ADVERTISE_ADDR`，控制台不会猜测服务器地址，而是提示访问地址未配置。

## Docker Compose

```bash
docker compose -f deploy/docker-compose.yml up --build
```

说明：

- Compose 默认启动 `server` 和 `agent`
- 若要让容器内的服务端直接提供 Web UI，需要先在仓库根目录执行 `cd web && npm install && npm run build`

## Kubernetes

基础清单位于：

- `deploy/k8s/server.yaml`
- `deploy/k8s/agent.yaml`

部署：

```bash
kubectl apply -f deploy/k8s/server.yaml
kubectl apply -f deploy/k8s/agent.yaml
```

## 验收路径

1. 登录 Web UI 或调用 `POST /api/login`
2. 确认 `GET /api/agents` 可看到 Agent 在线
3. 创建代理配置
4. 调用或点击 Start
5. Agent 轮询到 `start_tunnel` 任务，建立监听端口
6. Control Plane 中连接状态变为 `running`
7. `GET /api/audit` 可看到登录、创建、启动、停止记录

## 安全与扩展预留

当前版本已预留扩展接口与包结构，便于后续继续演进：

- 多跳 SSH / ProxyJump：可扩展 `internal/ssh`
- L7 审计：可扩展 `internal/proxy` 和 `internal/tunnel`
- 协议解析：可扩展 `internal/proxy`
- Zero Trust Access：可扩展 `internal/agent` 与 `internal/api`
- SSO / OIDC：可扩展 `internal/auth`

## 限制说明

- 当前版本使用内存存储，重启后不会保留数据
- 当前版本仅支持 `transport=tcp`；若提交 `udp` 会返回 unsupported transport
- SSH Host Key 当前使用 `InsecureIgnoreHostKey()`，生产环境应替换为可信校验
- 前端默认通过 Vite 开发模式运行，生产建议先构建 `web/dist`
