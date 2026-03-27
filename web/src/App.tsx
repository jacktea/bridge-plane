import React, { useState, useEffect, useMemo } from "react";
import { translations, Language } from "./i18n";
import { useHashRoute } from "./hooks/useHashRoute";
import { api } from "./api";
import { User, Connection, Secret, Agent, AuditLog } from "./types";
import { Layout } from "./components/Layout";
import { ConfirmModal } from "./components/ConfirmModal";
import { Login } from "./pages/Login";
import { Dashboard } from "./pages/Dashboard";
import { NewConnection } from "./pages/Connections/NewConnection";
import { Secrets } from "./pages/Secrets";
import { Agents } from "./pages/Agents";
import { Audit } from "./pages/Audit";

const STORAGE_KEYS = {
  lang: "bridgeplane_lang",
  theme: "bridgeplane_theme",
  token: "bridgeplane_token",
} as const;

const LEGACY_STORAGE_KEYS = {
  lang: "dbgw_lang",
  theme: "dbgw_theme",
  token: "dbgw_token",
} as const;

function getStoredValue(key: keyof typeof STORAGE_KEYS) {
  return localStorage.getItem(STORAGE_KEYS[key]) ?? localStorage.getItem(LEGACY_STORAGE_KEYS[key]);
}

export function App() {
  const route = useHashRoute();
  const [lang, setLang] = useState<Language>(() => {
    const saved = getStoredValue("lang") as Language;
    return saved || "zh";
  });

  const [theme, setTheme] = useState<"light" | "dark">(() => {
    const saved = getStoredValue("theme") as "light" | "dark";
    return saved || "dark";
  });

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", theme);
  }, [theme]);

  const t = (key: keyof typeof translations.en) => {
    return translations[lang][key] || translations["en"][key] || key;
  };

  const toggleLang = () => {
    const nextLang = lang === "en" ? "zh" : "en";
    setLang(nextLang);
    localStorage.setItem(STORAGE_KEYS.lang, nextLang);
  };

  const toggleTheme = () => {
    const nextTheme = theme === "dark" ? "light" : "dark";
    setTheme(nextTheme);
    localStorage.setItem(STORAGE_KEYS.theme, nextTheme);
  };

  const [token, setToken] = useState<string>(() => getStoredValue("token") || "");
  const [me, setMe] = useState<User | null>(null);
  const [connections, setConnections] = useState<Connection[]>([]);
  const [secrets, setSecrets] = useState<Secret[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [message, setMessage] = useState<string>("");
  const [loading, setLoading] = useState(false);
  const [confirmModal, setConfirmModal] = useState<{ title: string; onConfirm?: () => void } | null>(null);

  const canManageSecrets = me?.role === "admin" || me?.role === "dev";
  const canDeleteAgents = me?.role === "admin" || me?.role === "dev";

  const authenticated = Boolean(token);
  const editingConnectionId = useMemo(() => {
    const match = route.match(/^\/connections\/([^/]+)\/edit$/);
    return match?.[1] || "";
  }, [route]);
  const editingConnection = useMemo(
    () => (connections || []).find((connection) => connection.id === editingConnectionId) || null,
    [connections, editingConnectionId],
  );
  const isEditingConnection = Boolean(editingConnectionId);

  const pageTitle = useMemo(() => {
    if (isEditingConnection) {
      return t("editConnectionTitle");
    }
    switch (route) {
      case "/connections/new":
        return t("newConnection");
      case "/secrets":
        return t("secrets");
      case "/agents":
        return t("agents");
      case "/audit":
        return t("audit");
      default:
        return t("dashboard");
    }
  }, [isEditingConnection, route, lang]);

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
      const currentUser = await api<User>("/api/me", "GET", undefined, activeToken);
      const [connectionList, agentList, auditList] = await Promise.all([
        api<Connection[]>("/api/connections", "GET", undefined, activeToken),
        api<Agent[]>("/api/agents", "GET", undefined, activeToken),
        api<AuditLog[]>("/api/audit", "GET", undefined, activeToken),
      ]);
      const secretList =
        currentUser.role === "admin" || currentUser.role === "dev"
          ? await api<Secret[]>("/api/secrets", "GET", undefined, activeToken)
          : [];
      setMe(currentUser);
      setConnections(connectionList || []);
      setSecrets(secretList || []);
      setAgents(agentList || []);
      setAuditLogs(auditList || []);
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
    localStorage.removeItem(STORAGE_KEYS.token);
    localStorage.removeItem(LEGACY_STORAGE_KEYS.token);
    setToken("");
    setConnections([]);
    setSecrets([]);
    setAgents([]);
    setAuditLogs([]);
  }

  function handleLoginSuccess(newToken: string) {
    localStorage.setItem(STORAGE_KEYS.token, newToken);
    setToken(newToken);
    window.location.hash = "/dashboard";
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
    const target = connections.find((connection) => connection.id === id);
    if (target && (target.status === "running" || target.status === "starting" || target.status === "stopping")) {
      setMessage(t("stopBeforeEdit"));
      return;
    }
    window.location.hash = `/connections/${id}/edit`;
  }

  async function deleteConnection(id: string) {
    setConfirmModal({
      title: t("deleteConfirm"),
      onConfirm: async () => {
        try {
          setLoading(true);
          await api(`/api/connections/${id}`, "DELETE", undefined, token);
          await refreshAll();
        } catch (error) {
          setMessage(error instanceof Error ? error.message : "Delete failed");
        } finally {
          setLoading(false);
        }
      },
    });
  }

  async function deleteAgent(id: string) {
    setConfirmModal({
      title: t("deleteConfirm"),
      onConfirm: async () => {
        try {
          setLoading(true);
          await api(`/api/agents/${id}`, "DELETE", undefined, token);
          await refreshAll();
        } catch (error) {
          setMessage(error instanceof Error ? error.message : "Delete agent failed");
        } finally {
          setLoading(false);
        }
      },
    });
  }

  async function createConnectionSubmit(payload: any) {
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

  async function updateConnectionSubmit(payload: any) {
    if (!editingConnectionId) {
      return;
    }
    try {
      setLoading(true);
      await api(`/api/connections/${editingConnectionId}`, "PUT", payload, token);
      await refreshAll();
      window.location.hash = "/dashboard";
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Update connection failed");
    } finally {
      setLoading(false);
    }
  }

  async function createSecretSubmit(payload: any) {
    try {
      setLoading(true);
      await api("/api/secrets", "POST", payload, token);
      await refreshAll();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Create secret failed");
    } finally {
      setLoading(false);
    }
  }

  async function deleteSecret(id: string) {
    setConfirmModal({
      title: t("deleteConfirm"),
      onConfirm: async () => {
        try {
          setLoading(true);
          await api(`/api/secrets/${id}`, "DELETE", undefined, token);
          await refreshAll();
        } catch (error) {
          setMessage(error instanceof Error ? error.message : "Delete secret failed");
        } finally {
          setLoading(false);
        }
      },
    });
  }

  if (!authenticated) {
    return (
      <Login
        lang={lang}
        theme={theme}
        t={t}
        toggleLang={toggleLang}
        toggleTheme={toggleTheme}
        onLoginSuccess={handleLoginSuccess}
      />
    );
  }

  return (
    <Layout
      route={route}
      me={me}
      lang={lang}
      theme={theme}
      loading={loading}
      pageTitle={pageTitle}
      canManageSecrets={canManageSecrets}
      t={t}
      toggleLang={toggleLang}
      toggleTheme={toggleTheme}
      logout={logout}
      refreshAll={refreshAll}
    >
      {message ? <p className="banner error">{message}</p> : null}

      {route === "/connections/new" ? (
        <NewConnection
          agents={agents}
          secrets={secrets}
          loading={loading}
          t={t}
          submitLabel={t("createConnection")}
          title={t("createConnectionTitle")}
          onCancel={() => {
            window.location.hash = "/dashboard";
          }}
          onSubmit={createConnectionSubmit}
        />
      ) : null}

      {isEditingConnection && editingConnection ? (
        <NewConnection
          agents={agents}
          secrets={secrets}
          loading={loading}
          t={t}
          initialConnection={editingConnection}
          submitLabel={t("updateConnection")}
          title={t("editConnectionTitle")}
          onCancel={() => {
            window.location.hash = "/dashboard";
          }}
          onSubmit={updateConnectionSubmit}
        />
      ) : null}

      {route === "/secrets" && canManageSecrets ? (
        <Secrets
          secrets={secrets}
          loading={loading}
          lang={lang}
          t={t}
          createSecret={createSecretSubmit}
          deleteSecret={deleteSecret}
        />
      ) : null}

      {route === "/dashboard" ? (
        <Dashboard
          connections={connections}
          agents={agents}
          loading={loading}
          t={t}
          startConnection={startConnection}
          stopConnection={stopConnection}
          editConnection={editConnection}
          deleteConnection={deleteConnection}
        />
      ) : null}

      {route === "/agents" ? (
        <Agents agents={agents} lang={lang} loading={loading} canDeleteAgents={canDeleteAgents} t={t} deleteAgent={deleteAgent} />
      ) : null}

      {route === "/audit" ? <Audit auditLogs={auditLogs} lang={lang} t={t} /> : null}

      {confirmModal && (
        <ConfirmModal
          title={confirmModal.title}
          onConfirm={confirmModal.onConfirm}
          onCancel={() => setConfirmModal(null)}
          confirmText={confirmModal.onConfirm ? t("confirm") : t("confirm")}
          cancelText={t("cancel")}
        />
      )}
    </Layout>
  );
}
