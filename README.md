# BridgePlane

BridgePlane 是一个企业级桥接控制平面，提供 Control Plane、分布式 Agent、SSH Bastion / 直连两种数据面转发方式，以及 Web UI、RBAC 和审计日志。

## 架构

```text
Browser -> BridgePlane API -> Agent -> (SSH or Direct TCP) -> Target Service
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
go run ./cmd/server
```

也可以使用 Viper 配置文件：

```bash
mkdir -p config
cp config/server.yaml config/server.local.yaml
go run ./cmd/server -c config/server.local.yaml
```

或者直接编辑仓库中的示例配置后运行：

```bash
go run ./cmd/server
```

如果要启用 SQLite 持久化：

```bash
mkdir -p data
BRIDGEPLANE_SERVER_STORE_BACKEND=sqlite \
BRIDGEPLANE_SERVER_SQLITE_PATH=./data/bridgeplane.db \
go run ./cmd/server
```

默认管理员账号：

- 用户名：`admin`
- 密码：`admin123`

### 2. 启动 Agent

```bash
BRIDGEPLANE_CONTROL_PLANE_URL=http://localhost:8080 \
BRIDGEPLANE_AGENT_BOOTSTRAP_TOKEN=agent-bootstrap-token \
BRIDGEPLANE_AGENT_ADVERTISE_ADDR=10.0.0.15 \
BRIDGEPLANE_AGENT_BIND_ADDR=0.0.0.0 \
BRIDGEPLANE_AGENT_PORT_RANGE=20000-20100 \
BRIDGEPLANE_AGENT_NAME=local-agent \
go run ./cmd/agent
```

或者使用配置文件：

```bash
mkdir -p config
cp config/agent.yaml config/agent.local.yaml
go run ./cmd/agent -c config/agent.local.yaml
```

或者直接编辑仓库中的示例配置后运行：

```bash
go run ./cmd/agent
```

说明：

- `BRIDGEPLANE_AGENT_BIND_ADDR` 默认为 `0.0.0.0`，代理端口默认监听所有网卡
- `BRIDGEPLANE_AGENT_PORT_RANGE` 可选，格式为 `start-end`；当连接的本地端口填 `0` 时，Agent 会优先在该范围内自动分配端口，否则仍沿用系统随机端口
- `BRIDGEPLANE_AGENT_ADVERTISE_ADDR` 用于控制台生成建议访问地址，建议配置为客户端可达的服务器地址
- `BRIDGEPLANE_SERVER_STORE_BACKEND` 支持 `memory` 与 `sqlite`，默认 `memory`
- `BRIDGEPLANE_SERVER_SQLITE_PATH` 仅在 `store_backend=sqlite` 时必填
- Viper 默认优先搜索 `./server.yaml`、`./agent.yaml`、`./config/server.yaml`、`./config/agent.yaml`、`/etc/bridge-plane/`
- 也支持显式指定配置文件：`BRIDGEPLANE_SERVER_CONFIG_FILE=/path/to/server.yaml`、`BRIDGEPLANE_AGENT_CONFIG_FILE=/path/to/agent.yaml`
- 环境变量优先级高于配置文件，仍然可以覆盖文件中的同名配置

`server.yaml` 示例中的新增配置项：

```yaml
content_path: ""
store_backend: "memory"
sqlite_path: ""
```

`agent.yaml` 中与自动端口分配相关的配置项：

```yaml
bind_addr: "0.0.0.0"
port_range: "20000-20100"
```

### 3. 启动 Web UI

```bash
cd web
npm install
npm run dev
```

默认访问：

- API: 同域部署时默认走 `/api`；本地开发若前端与后端分开运行，可通过 `VITE_API_BASE_URL=http://localhost:8080` 指定后端地址
- Web UI: [http://localhost:5173](http://localhost:5173)

如果先执行 `npm run build`，服务端会自动尝试从 `web/dist` 提供静态页面。

如果需要把前后端统一挂在子路径下，例如 `/bridge-plane/`，请为 Control Plane 配置：

```bash
BRIDGEPLANE_SERVER_CONTENT_PATH=/bridge-plane
```

此时浏览器访问地址、前端 API 请求地址，以及服务端静态资源入口都会一起切换到 `/bridge-plane` 前缀。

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

### Secret

- `POST /api/secrets`
- `GET /api/secrets`
- `DELETE /api/secrets/{id}`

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
    "user": "bridgeplane",
    "authType": "key",
    "secretId": "sec_xxx"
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

SSH key 模式要求：

- 先在控制台的 Secrets 页面创建 `ssh_private_key`
- 连接配置中通过 `jump.secretId` 引用密钥
- 不再要求用户填写 Agent 机器上的私钥文件路径

SQLite 持久化说明：

- `users`、`connections`、`secrets`、`agents`、`tasks`、`audit_logs` 都会落盘
- 当前版本的 `secret` 会以明文形式保存在 SQLite 文件中，请自行保证宿主机磁盘与备份介质安全
- Control Plane 重启后，会把 `running` / `starting` / `stopping` 连接和未完成任务统一收敛为 `error`，避免展示过期运行态

连接启动后，控制台会显示两种地址：

- `Bind Address`：Agent 实际监听地址
- `Access Address`：基于 `AdvertiseAddr:<localPort>` 生成的建议访问地址

如果未配置 `BRIDGEPLANE_AGENT_ADVERTISE_ADDR`，控制台不会猜测服务器地址，而是提示访问地址未配置。

## Nginx 子路径部署

当 Nginx 统一转发前端和后端，并且必须使用固定前缀时，可以把 BridgePlane 部署在 `/bridge-plane/` 下。

服务端示例：

```bash
BRIDGEPLANE_SERVER_ADDR=:8080
BRIDGEPLANE_SERVER_CONTENT_PATH=/bridge-plane
BRIDGEPLANE_WEB_DIR=/app/web/dist
```

Agent 示例：

```bash
BRIDGEPLANE_CONTROL_PLANE_URL=https://example.com/bridge-plane
BRIDGEPLANE_AGENT_BOOTSTRAP_TOKEN=agent-bootstrap-token
go run ./cmd/agent
```

Nginx 示例：

```nginx
location = /bridge-plane {
    return 301 /bridge-plane/;
}

location /bridge-plane/ {
    proxy_pass http://bridgeplane:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

说明：

- 这里的 `proxy_pass` 不能带尾部 `/`，否则 Nginx 会把 `/bridge-plane/` 前缀剥掉
- 前端构建产物会使用相对静态资源路径，因此可直接在 `/bridge-plane/` 下加载
- 如果不配置 `BRIDGEPLANE_SERVER_CONTENT_PATH`，系统仍按根路径 `/` 部署

## Docker Compose

```bash
docker compose -f deploy/docker-compose.yml up --build
```

说明：

- Compose 默认启动 `server` 和 `agent`
- Agent 使用 bridge 网络并通过 `20000-20100` 端口区间映射暴露代理端口，无需 `host` 网络模式
- `BRIDGEPLANE_AGENT_PORT_RANGE` 必须与 `ports` 中的映射区间保持一致
- `BRIDGEPLANE_AGENT_ADVERTISE_ADDR` 需要替换为客户端可访问 Docker 宿主机的地址
- 若要让容器内的服务端直接提供 Web UI，需要先在仓库根目录执行 `cd web && npm install && npm run build`
- 若要在 Compose 中启用 SQLite，请额外配置 `BRIDGEPLANE_SERVER_STORE_BACKEND=sqlite`、`BRIDGEPLANE_SERVER_SQLITE_PATH=/data/bridgeplane.db`，并为 `/data` 挂载持久卷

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

- 当前版本支持 `memory` 与 `sqlite` 两种 server 存储后端，默认仍为 `memory`
- 当前版本仅支持 `transport=tcp`；若提交 `udp` 会返回 unsupported transport
- SSH Host Key 当前使用 `InsecureIgnoreHostKey()`，生产环境应替换为可信校验
- 前端默认通过 Vite 开发模式运行，生产建议先构建 `web/dist`
- `sqlite` 模式下 secret 当前为明文落盘，尚未做应用层加密
- 当前版本默认名称、镜像名与环境变量前缀已切换到 `BridgePlane` / `bridgeplane-*` / `BRIDGEPLANE_*`

## License

Apache-2.0
