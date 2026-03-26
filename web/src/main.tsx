import React, { FormEvent, useEffect, useMemo, useState } from "react";
import ReactDOM from "react-dom/client";
import "./styles.css";

type User = {
  subject: string;
  username: string;
  role: string;
  kind: string;
};

type Agent = {
  id: string;
  name: string;
  version: string;
  advertiseAddr?: string;
  bindAddr?: string;
  status: string;
  lastSeen: string;
  labels?: Record<string, string>;
};

type Connection = {
  id: string;
  name: string;
  mode: string;
  agentId: string;
  localPort: number;
  status: string;
  lastError?: string;
  jump: {
    host: string;
    port: number;
    user: string;
    authType: string;
    password?: string;
    keyPath?: string;
  };
  target: {
    host: string;
    port: number;
    type: string;
  };
};

type AuditLog = {
  userId: string;
  action: string;
  target: string;
  time: string;
};

const apiBase = import.meta.env.VITE_API_BASE_URL || "http://localhost:8080";

async function api<T>(path: string, method = "GET", body?: unknown, token?: string): Promise<T> {
  const response = await fetch(`${apiBase}${path}`, {
    method,
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {})
    },
    body: body ? JSON.stringify(body) : undefined
  });

  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(data.error || `HTTP ${response.status}`);
  }
  return data as T;
}

function useHashRoute() {
  const [route, setRoute] = useState(window.location.hash || "#/dashboard");
  useEffect(() => {
    const handler = () => setRoute(window.location.hash || "#/dashboard");
    window.addEventListener("hashchange", handler);
    return () => window.removeEventListener("hashchange", handler);
  }, []);
  return route.replace(/^#/, "");
}

function getAgentByID(agents: Agent[], agentID: string) {
  return agents.find((agent) => agent.id === agentID);
}

function getBindAddress(agent?: Agent) {
  return agent?.bindAddr || "0.0.0.0";
}

function getAccessAddress(agent: Agent | undefined, localPort: number) {
  if (!localPort) {
    return "-";
  }
  if (!agent?.advertiseAddr) {
    return "Advertise address not configured";
  }
  return `${agent.advertiseAddr}:${localPort}`;
}

function App() {
  const route = useHashRoute();
  const [token, setToken] = useState<string>(() => localStorage.getItem("dbgw_token") || "");
  const [connectionMode, setConnectionMode] = useState("ssh");
  const [me, setMe] = useState<User | null>(null);
  const [connections, setConnections] = useState<Connection[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [message, setMessage] = useState<string>("");
  const [loading, setLoading] = useState(false);

  const authenticated = Boolean(token);
  const pageTitle = useMemo(() => {
    switch (route) {
      case "/connections/new":
        return "Create Connection";
      case "/agents":
        return "Agents";
      case "/audit":
        return "Audit";
      default:
        return "Dashboard";
    }
  }, [route]);

  useEffect(() => {
    if (!token) {
      setMe(null);
      return;
    }
    void refreshAll(token);
  }, [token]);

  async function refreshAll(activeToken = token) {
    try {
      setLoading(true);
      const [currentUser, connectionList, agentList, auditList] = await Promise.all([
        api<User>("/api/me", "GET", undefined, activeToken),
        api<Connection[]>("/api/connections", "GET", undefined, activeToken),
        api<Agent[]>("/api/agents", "GET", undefined, activeToken),
        api<AuditLog[]>("/api/audit", "GET", undefined, activeToken)
      ]);
      setMe(currentUser);
      setConnections(connectionList);
      setAgents(agentList);
      setAuditLogs(auditList);
      setMessage("");
    } catch (error) {
      const text = error instanceof Error ? error.message : "Unknown error";
      setMessage(text);
      if (text.toLowerCase().includes("unauthorized")) {
        logout();
      }
    } finally {
      setLoading(false);
    }
  }

  function logout() {
    localStorage.removeItem("dbgw_token");
    setToken("");
    setConnections([]);
    setAgents([]);
    setAuditLogs([]);
  }

  async function handleLogin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    try {
      setLoading(true);
      const result = await api<{ token: string }>("/api/login", "POST", {
        username: String(form.get("username") || ""),
        password: String(form.get("password") || "")
      });
      localStorage.setItem("dbgw_token", result.token);
      setToken(result.token);
      window.location.hash = "/dashboard";
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Login failed");
    } finally {
      setLoading(false);
    }
  }

  async function startConnection(id: string) {
    try {
      setLoading(true);
      await api(`/api/connections/${id}/start`, "POST", {}, token);
      await refreshAll();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Start failed");
    } finally {
      setLoading(false);
    }
  }

  async function stopConnection(id: string) {
    try {
      setLoading(true);
      await api(`/api/connections/${id}/stop`, "POST", {}, token);
      await refreshAll();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Stop failed");
    } finally {
      setLoading(false);
    }
  }

  async function createConnection(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const payload = {
      name: String(form.get("name") || ""),
      mode: String(form.get("mode") || "ssh"),
      agentId: String(form.get("agentId") || ""),
      localPort: Number(form.get("localPort") || 0),
      jump: {
        host: String(form.get("jumpHost") || ""),
        port: Number(form.get("jumpPort") || 22),
        user: String(form.get("jumpUser") || ""),
        authType: String(form.get("authType") || "password"),
        password: String(form.get("jumpPassword") || ""),
        keyPath: String(form.get("jumpKeyPath") || "")
      },
      target: {
        host: String(form.get("targetHost") || ""),
        port: Number(form.get("targetPort") || 5432),
        type: String(form.get("targetType") || "postgres")
      }
    };
    try {
      setLoading(true);
      await api("/api/connections", "POST", payload, token);
      await refreshAll();
      window.location.hash = "/dashboard";
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Create connection failed");
    } finally {
      setLoading(false);
    }
  }

  if (!authenticated) {
    return (
      <div className="auth-shell">
        <div className="hero-card">
          <p className="eyebrow">Enterprise DB Gateway</p>
          <h1>Secure database access through audited agents, SSH bastions, or direct edge forwarding.</h1>
          <p className="lede">
            One control plane, distributed edge agents, unified tunnel addresses,
            and full RBAC plus audit coverage.
          </p>
        </div>
        <form className="login-card" onSubmit={handleLogin}>
          <h2>Sign In</h2>
          <label>
            Username
            <input name="username" defaultValue="admin" />
          </label>
          <label>
            Password
            <input name="password" type="password" defaultValue="admin123" />
          </label>
          <button disabled={loading} type="submit">
            {loading ? "Signing in..." : "Login"}
          </button>
          {message ? <p className="banner error">{message}</p> : null}
        </form>
      </div>
    );
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div>
          <p className="eyebrow">DB Gateway</p>
          <h2>Control Plane</h2>
        </div>
        <nav>
          <a href="#/dashboard">Dashboard</a>
          <a href="#/connections/new">New Connection</a>
          <a href="#/agents">Agents</a>
          <a href="#/audit">Audit</a>
        </nav>
        <div className="sidebar-footer">
          <p>{me?.username}</p>
          <span>{me?.role}</span>
          <button onClick={logout}>Logout</button>
        </div>
      </aside>

      <main className="content">
        <header className="page-header">
          <div>
            <p className="eyebrow">Operations</p>
            <h1>{pageTitle}</h1>
          </div>
          <button disabled={loading} onClick={() => void refreshAll()}>
            Refresh
          </button>
        </header>

        {message ? <p className="banner error">{message}</p> : null}

        {route === "/connections/new" ? (
          <section className="panel">
            <h3>Create a new tunnel profile</h3>
            <form className="grid-form" onSubmit={createConnection}>
              <label>
                Name
                <input name="name" placeholder="finance-postgres" required />
              </label>
              <label>
                Agent
                <select name="agentId" required>
                  <option value="">Select agent</option>
                  {agents.map((agent) => (
                    <option key={agent.id} value={agent.id}>
                      {agent.name} ({agent.status})
                    </option>
                  ))}
                </select>
              </label>
              <label>
                Local Port
                <input name="localPort" type="number" placeholder="0 for random" defaultValue="0" />
              </label>
              <label>
                Mode
                <select name="mode" value={connectionMode} onChange={(event) => setConnectionMode(event.target.value)}>
                  <option value="ssh">ssh</option>
                  <option value="direct">direct</option>
                </select>
              </label>
              <label>
                DB Type
                <input name="targetType" placeholder="postgres/mysql/mssql" defaultValue="postgres" />
              </label>
              {connectionMode === "ssh" ? (
                <>
                  <label>
                    Jump Host
                    <input name="jumpHost" placeholder="bastion.internal" required />
                  </label>
                  <label>
                    Jump Port
                    <input name="jumpPort" type="number" defaultValue="22" required />
                  </label>
                  <label>
                    Jump User
                    <input name="jumpUser" placeholder="dbgw" required />
                  </label>
                  <label>
                    Auth Type
                    <select name="authType" defaultValue="password">
                      <option value="password">password</option>
                      <option value="key">key</option>
                    </select>
                  </label>
                  <label>
                    Jump Password
                    <input name="jumpPassword" type="password" placeholder="only for password auth" />
                  </label>
                  <label>
                    Jump Key Path
                    <input name="jumpKeyPath" placeholder="/keys/id_rsa" />
                  </label>
                </>
              ) : (
                <div className="mode-note">
                  Direct mode skips SSH bastion. The selected Agent must have direct TCP reachability to the target database.
                </div>
              )}
              <label>
                Target Host
                <input name="targetHost" placeholder="10.0.0.15" required />
              </label>
              <label>
                Target Port
                <input name="targetPort" type="number" defaultValue="5432" required />
              </label>
              <div className="form-actions">
                <button disabled={loading} type="submit">
                  {loading ? "Saving..." : "Create Connection"}
                </button>
              </div>
            </form>
          </section>
        ) : null}

        {route === "/dashboard" ? (
          <section className="panel">
            <div className="stats">
              <article>
                <span>Connections</span>
                <strong>{connections.length}</strong>
              </article>
              <article>
                <span>Online Agents</span>
                <strong>{agents.filter((agent) => agent.status === "online").length}</strong>
              </article>
              <article>
                <span>Running Tunnels</span>
                <strong>{connections.filter((connection) => connection.status === "running").length}</strong>
              </article>
            </div>
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Agent</th>
                  <th>Status</th>
                  <th>Bind Address</th>
                  <th>Access Address</th>
                  <th>Target</th>
                  <th>Action</th>
                </tr>
              </thead>
              <tbody>
                {connections.map((connection) => {
                  const agent = getAgentByID(agents, connection.agentId);
                  return <tr key={connection.id}>
                    <td>
                      {connection.name}
                      <div className="mode-chip">{connection.mode || "ssh"}</div>
                    </td>
                    <td>{agent?.name || connection.agentId}</td>
                    <td>
                      <span className={`status ${connection.status}`}>{connection.status}</span>
                    </td>
                    <td>{connection.localPort ? `${getBindAddress(agent)}:${connection.localPort}` : "-"}</td>
                    <td>{getAccessAddress(agent, connection.localPort)}</td>
                    <td>
                      {connection.target.host}:{connection.target.port}
                    </td>
                    <td className="actions">
                      <button disabled={loading} onClick={() => void startConnection(connection.id)}>
                        Start
                      </button>
                      <button className="secondary" disabled={loading} onClick={() => void stopConnection(connection.id)}>
                        Stop
                      </button>
                    </td>
                  </tr>;
                })}
              </tbody>
            </table>
          </section>
        ) : null}

        {route === "/agents" ? (
          <section className="panel">
            <h3>Registered Agents</h3>
            <table>
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Name</th>
                  <th>Version</th>
                  <th>Advertise</th>
                  <th>Bind</th>
                  <th>Status</th>
                  <th>Last Seen</th>
                </tr>
              </thead>
              <tbody>
                {agents.map((agent) => (
                  <tr key={agent.id}>
                    <td>{agent.id}</td>
                    <td>{agent.name}</td>
                    <td>{agent.version}</td>
                    <td>{agent.advertiseAddr || "Not configured"}</td>
                    <td>{agent.bindAddr || "0.0.0.0"}</td>
                    <td>
                      <span className={`status ${agent.status}`}>{agent.status}</span>
                    </td>
                    <td>{new Date(agent.lastSeen).toLocaleString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        ) : null}

        {route === "/audit" ? (
          <section className="panel">
            <h3>Audit Trail</h3>
            <table>
              <thead>
                <tr>
                  <th>Time</th>
                  <th>User</th>
                  <th>Action</th>
                  <th>Target</th>
                </tr>
              </thead>
              <tbody>
                {auditLogs.map((entry, index) => (
                  <tr key={`${entry.time}-${index}`}>
                    <td>{new Date(entry.time).toLocaleString()}</td>
                    <td>{entry.userId}</td>
                    <td>{entry.action}</td>
                    <td>{entry.target}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        ) : null}
      </main>
    </div>
  );
}

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
);
