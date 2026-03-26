import React, { FormEvent, useEffect, useMemo, useState } from "react";
import ReactDOM from "react-dom/client";
import "./styles.css";
import { translations, Language } from "./i18n";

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
  transport: string;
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
    label?: string;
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

function getAccessAddress(agent: Agent | undefined, localPort: number, t: (key: keyof typeof translations.en) => string) {
  if (!localPort) {
    return "-";
  }
  if (!agent?.advertiseAddr) {
    return t('notConfigured');
  }
  return `${agent.advertiseAddr}:${localPort}`;
}

function App() {
  const route = useHashRoute();
  const [lang, setLang] = useState<Language>(() => {
    const saved = localStorage.getItem("dbgw_lang") as Language;
    return saved || 'zh';
  });
  
  const [theme, setTheme] = useState<'light'|'dark'>(() => {
    const saved = localStorage.getItem("dbgw_theme") as 'light'|'dark';
    return saved || 'dark';
  });

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
  }, [theme]);

  const t = (key: keyof typeof translations.en) => {
    return translations[lang][key] || translations['en'][key] || key;
  };

  const toggleLang = () => {
    const nextLang = lang === 'en' ? 'zh' : 'en';
    setLang(nextLang);
    localStorage.setItem("dbgw_lang", nextLang);
  };

  const toggleTheme = () => {
    const nextTheme = theme === 'dark' ? 'light' : 'dark';
    setTheme(nextTheme);
    localStorage.setItem("dbgw_theme", nextTheme);
  };

  const [token, setToken] = useState<string>(() => localStorage.getItem("dbgw_token") || "");
  const [connectionMode, setConnectionMode] = useState("ssh");
  const [me, setMe] = useState<User | null>(null);
  const [connections, setConnections] = useState<Connection[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [message, setMessage] = useState<string>("");
  const [loading, setLoading] = useState(false);

  const [serviceLabel, setServiceLabel] = useState<string>("http");
  const [targetPort, setTargetPort] = useState<number | "">(80);
  const [authType, setAuthType] = useState<string>("password");

  const handleServiceChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
    const val = e.target.value;
    setServiceLabel(val);
    if (val === "http") setTargetPort(80);
    else if (val === "https") setTargetPort(443);
    else if (val === "redis") setTargetPort(6379);
    else if (val === "postgresql") setTargetPort(5432);
    else if (val === "mysql") setTargetPort(3306);
    else if (val === "smtp") setTargetPort(25);
    else setTargetPort("");
  };

  const authenticated = Boolean(token);
  
  const pageTitle = useMemo(() => {
    switch (route) {
      case "/connections/new": return t('newConnection');
      case "/agents": return t('agents');
      case "/audit": return t('audit');
      default: return t('dashboard');
    }
  }, [route, lang]);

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
      setMessage(error instanceof Error ? error.message : t('loginFailed'));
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

  async function editConnection(id: string) {
    alert("Edit not implemented on web console yet.");
  }

  async function deleteConnection(id: string) {
    if (!confirm("Are you sure you want to delete this connection?")) return;
    try {
      setLoading(true);
      await api(`/api/connections/${id}`, "DELETE", undefined, token);
      await refreshAll();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Delete failed");
    } finally {
      setLoading(false);
    }
  }

  async function createConnection(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const payload = {
      name: String(form.get("name") || ""),
      transport: "tcp",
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
        port: Number(form.get("targetPort") || 0),
        label: String(form.get("targetLabel") || "")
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
        <div className="auth-container">
          <div className="hero-content">
            <p className="eyebrow">{t('appTitle')}</p>
            <h1>{t('heroDescription')}</h1>
            <p className="lede">{t('heroSubtitle')}</p>
          </div>
          <form className="login-card" onSubmit={handleLogin}>
            <h2>{t('signIn')}</h2>
            <label>
              {t('username')}
              <input name="username" defaultValue="admin" />
            </label>
            <label>
              {t('password')}
              <input name="password" type="password" defaultValue="admin123" />
            </label>
            <button disabled={loading} type="submit">
              {loading ? t('signingIn') : t('login')}
            </button>
            {message ? <p className="banner error">{message}</p> : null}
            <div style={{display: 'flex', gap: '0.5rem', marginTop: '0.5rem'}}>
              <button type="button" className="ghost" onClick={toggleLang}>
                {lang === 'en' ? '🇨🇳 中文' : '🇺🇸 English'}
              </button>
              <button type="button" className="ghost" onClick={toggleTheme}>
                {theme === 'dark' ? t('themeLight') : t('themeDark')}
              </button>
            </div>
          </form>
        </div>
      </div>
    );
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="sidebar-header">
          <p className="eyebrow">DB Gateway</p>
          <h2>{t('controlPlane')}</h2>
        </div>
        <nav>
          <a href="#/dashboard" className={route === "/dashboard" ? "active" : ""}>{t('dashboard')}</a>
          <a href="#/connections/new" className={route === "/connections/new" ? "active" : ""}>{t('newConnection')}</a>
          <a href="#/agents" className={route === "/agents" ? "active" : ""}>{t('agents')}</a>
          <a href="#/audit" className={route === "/audit" ? "active" : ""}>{t('audit')}</a>
        </nav>
        <div className="sidebar-footer">
          <div className="user-info">
            <strong>{me?.username}</strong>
            <span>{me?.role}</span>
          </div>
          <button className="ghost" onClick={logout}>{t('logout')}</button>
        </div>
      </aside>

      <main className="content">
        <header className="page-header">
          <div>
            <p className="eyebrow">{t('operations')}</p>
            <h1>{pageTitle}</h1>
          </div>
          <div className="header-actions">
            <button className="secondary" onClick={toggleTheme}>
              {theme === 'dark' ? '☀️' : '🌙'}
            </button>
            <button className="secondary" onClick={toggleLang}>
              {lang === 'en' ? '中' : 'En'}
            </button>
            <button className="secondary" disabled={loading} onClick={() => void refreshAll()}>
              {t('refresh')}
            </button>
          </div>
        </header>

        {message ? <p className="banner error">{message}</p> : null}

        {route === "/connections/new" ? (
          <section className="panel">
            <h3>{t('createProfile')}</h3>
            <form className="grid-form" onSubmit={createConnection}>
              <label>
                {t('name')}
                <input name="name" placeholder="internal-api-ssh" required />
              </label>
              <label>
                {t('agent')}
                <select name="agentId" required>
                  <option value="">{t('selectAgent')}</option>
                  {agents.map((agent) => (
                    <option key={agent.id} value={agent.id}>
                      {agent.name} ({agent.status})
                    </option>
                  ))}
                </select>
              </label>
              <label>
                {t('localPort')}
                <input name="localPort" type="number" placeholder="0 for random" defaultValue="0" />
              </label>
              <label>
                {t('mode')}
                <select name="mode" value={connectionMode} onChange={(event) => setConnectionMode(event.target.value)}>
                  <option value="ssh">ssh</option>
                  <option value="direct">direct</option>
                </select>
              </label>
              <label>
                {t('serviceLabel')}
                <select name="serviceLabelSelect" value={serviceLabel} onChange={handleServiceChange}>
                  <option value="http">http</option>
                  <option value="https">https</option>
                  <option value="redis">redis</option>
                  <option value="postgresql">postgresql</option>
                  <option value="mysql">mysql</option>
                  <option value="smtp">smtp</option>
                  <option value="custom">自定义 (Custom)</option>
                </select>
                <input type="hidden" name="targetLabel" value={serviceLabel === 'custom' ? '' : serviceLabel} />
              </label>
              {connectionMode === "ssh" ? (
                <>
                  <label>
                    {t('jumpHost')}
                    <input name="jumpHost" placeholder="bastion.internal" required />
                  </label>
                  <label>
                    {t('jumpPort')}
                    <input name="jumpPort" type="number" defaultValue="22" required />
                  </label>
                  <label>
                    {t('jumpUser')}
                    <input name="jumpUser" placeholder="dbgw" required />
                  </label>
                  <label>
                    {t('authType')}
                    <select name="authType" value={authType} onChange={(e) => setAuthType(e.target.value)}>
                      <option value="password">password</option>
                      <option value="key">key</option>
                    </select>
                  </label>
                  {authType === "password" && (
                    <label>
                      {t('jumpPassword')}
                      <input name="jumpPassword" type="password" placeholder="" />
                    </label>
                  )}
                  {authType === "key" && (
                    <label>
                      {t('jumpKeyPath')}
                      <input name="jumpKeyPath" placeholder="/keys/id_rsa" />
                    </label>
                  )}
                </>
              ) : (
                <div className="mode-note">
                  {t('directModeNote')}
                </div>
              )}
              <label>
                {t('targetHost')}
                <input name="targetHost" placeholder="10.0.0.15" required />
              </label>
              <label>
                {t('targetPort')}
                <input name="targetPort" type="number" placeholder="443" required value={targetPort} onChange={(e) => setTargetPort(e.target.value ? Number(e.target.value) : "")} />
              </label>
              <div className="form-actions">
                <button disabled={loading} type="submit">
                  {loading ? t('saving') : t('createConnection')}
                </button>
              </div>
            </form>
          </section>
        ) : null}

        {route === "/dashboard" ? (
          <>
            <div className="stats">
              <article>
                <span>{t('statsConnections')}</span>
                <strong>{connections.length}</strong>
              </article>
              <article>
                <span>{t('statsOnlineAgents')}</span>
                <strong>{agents.filter((agent) => agent.status === "online").length}</strong>
              </article>
              <article>
                <span>{t('statsRunningTunnels')}</span>
                <strong>{connections.filter((connection) => connection.status === "running").length}</strong>
              </article>
            </div>
            <section className="panel" style={{ padding: 0 }}>
              <table style={{ margin: 0 }}>
                <thead>
                  <tr>
                    <th>{t('colName')}</th>
                    <th>{t('colAgent')}</th>
                    <th>{t('colStatus')}</th>
                    <th>{t('colBindAddr')}</th>
                    <th>{t('colAccessAddr')}</th>
                    <th>{t('colTarget')}</th>
                    <th>{t('colAction')}</th>
                  </tr>
                </thead>
                <tbody>
                  {connections.map((connection) => {
                    const agent = getAgentByID(agents, connection.agentId);
                    const statusKey = ('status' + connection.status.charAt(0).toUpperCase() + connection.status.slice(1)) as keyof typeof translations.en;
                    const displayStatus = t(statusKey) || connection.status;
                    
                    return <tr key={connection.id}>
                      <td>
                        <div style={{fontWeight: 600, marginBottom: '0.3rem'}}>{connection.name}</div>
                        <div className="mode-chip">{`${connection.transport || "tcp"} / ${connection.mode || "ssh"}`}</div>
                        {connection.target.label ? (
                          <div style={{fontSize: '0.8rem', opacity: 0.7, marginTop: '0.3rem'}}>{connection.target.label}</div>
                        ) : null}
                      </td>
                      <td>{agent?.name || connection.agentId}</td>
                      <td>
                        <span className={`status ${connection.status}`}>{displayStatus}</span>
                      </td>
                      <td style={{fontFamily: 'monospace'}}>{connection.localPort ? `${getBindAddress(agent)}:${connection.localPort}` : "-"}</td>
                      <td style={{fontFamily: 'monospace'}}>{getAccessAddress(agent, connection.localPort, t)}</td>
                      <td style={{fontFamily: 'monospace'}}>
                        {connection.target.host}:{connection.target.port}
                      </td>
                      <td className="actions">
                        {connection.status === "stopped" || connection.status === "offline" || connection.status === "error" || !connection.status ? (
                          <button disabled={loading} onClick={() => void startConnection(connection.id)}>
                            {t('actionStart')}
                          </button>
                        ) : (
                          <button className="secondary" disabled={loading} onClick={() => void stopConnection(connection.id)}>
                            {t('actionStop')}
                          </button>
                        )}
                        <button className="ghost" disabled={loading} onClick={() => void editConnection(connection.id)}>
                          {t('actionEdit')}
                        </button>
                        <button className="ghost" style={{color: 'var(--danger)'}} disabled={loading} onClick={() => void deleteConnection(connection.id)}>
                          {t('actionDelete')}
                        </button>
                      </td>
                    </tr>;
                  })}
                </tbody>
              </table>
            </section>
          </>
        ) : null}

        {route === "/agents" ? (
          <section className="panel" style={{ padding: 0 }}>
            <table style={{ margin: 0 }}>
              <thead>
                <tr>
                  <th>{t('colId')}</th>
                  <th>{t('colName')}</th>
                  <th>{t('colVersion')}</th>
                  <th>{t('colAdvertise')}</th>
                  <th>{t('colBindAddr')}</th>
                  <th>{t('colStatus')}</th>
                  <th>{t('colLastSeen')}</th>
                </tr>
              </thead>
              <tbody>
                {agents.map((agent) => {
                  const statusKey = ('status' + agent.status.charAt(0).toUpperCase() + agent.status.slice(1)) as keyof typeof translations.en;
                  const displayStatus = t(statusKey) || agent.status;
                  return (
                  <tr key={agent.id}>
                    <td style={{fontFamily: 'monospace', fontSize: '0.8rem', color: 'var(--muted)'}}>{agent.id.slice(0, 8)}...</td>
                    <td style={{fontWeight: 600}}>{agent.name}</td>
                    <td style={{fontFamily: 'monospace'}}>{agent.version}</td>
                    <td style={{fontFamily: 'monospace'}}>{agent.advertiseAddr || <span style={{color: 'var(--muted)'}}>{t('notConfigured')}</span>}</td>
                    <td style={{fontFamily: 'monospace'}}>{agent.bindAddr || "0.0.0.0"}</td>
                    <td>
                      <span className={`status ${agent.status}`}>{displayStatus}</span>
                    </td>
                    <td style={{color: 'var(--muted)', fontSize: '0.85rem'}}>{new Date(agent.lastSeen).toLocaleString(lang === 'zh' ? 'zh-CN' : 'en-US')}</td>
                  </tr>
                )})}
              </tbody>
            </table>
          </section>
        ) : null}

        {route === "/audit" ? (
          <section className="panel" style={{ padding: 0 }}>
            <table style={{ margin: 0 }}>
              <thead>
                <tr>
                  <th>{t('colTime')}</th>
                  <th>{t('colUser')}</th>
                  <th>{t('colAction')}</th>
                  <th>{t('colTarget')}</th>
                </tr>
              </thead>
              <tbody>
                {auditLogs.map((entry, index) => (
                  <tr key={`${entry.time}-${index}`}>
                    <td style={{color: 'var(--muted)', fontSize: '0.85rem'}}>{new Date(entry.time).toLocaleString(lang === 'zh' ? 'zh-CN' : 'en-US')}</td>
                    <td style={{fontWeight: 600}}>{entry.userId}</td>
                    <td><span className="mode-chip" style={{marginTop: 0}}>{entry.action}</span></td>
                    <td style={{fontFamily: 'monospace'}}>{entry.target}</td>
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
