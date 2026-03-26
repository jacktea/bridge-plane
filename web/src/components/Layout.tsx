import React from "react";
import { User } from "../types";
import { translations, Language } from "../i18n";

interface LayoutProps {
  children: React.ReactNode;
  route: string;
  me: User | null;
  lang: Language;
  theme: "light" | "dark";
  loading: boolean;
  pageTitle: string;
  canManageSecrets: boolean;
  t: (key: keyof typeof translations.en) => string;
  toggleLang: () => void;
  toggleTheme: () => void;
  logout: () => void;
  refreshAll: () => Promise<void>;
}

export function Layout({
  children,
  route,
  me,
  lang,
  theme,
  loading,
  pageTitle,
  canManageSecrets,
  t,
  toggleLang,
  toggleTheme,
  logout,
  refreshAll,
}: LayoutProps) {
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="sidebar-header">
          <p className="eyebrow">BridgePlane</p>
          <h2>{t("controlPlane")}</h2>
        </div>
        <nav>
          <a href="#/dashboard" className={route === "/dashboard" ? "active" : ""}>
            {t("dashboard")}
          </a>
          <a href="#/connections/new" className={route === "/connections/new" ? "active" : ""}>
            {t("newConnection")}
          </a>
          {canManageSecrets ? (
            <a href="#/secrets" className={route === "/secrets" ? "active" : ""}>
              {t("secrets")}
            </a>
          ) : null}
          <a href="#/agents" className={route === "/agents" ? "active" : ""}>
            {t("agents")}
          </a>
          <a href="#/audit" className={route === "/audit" ? "active" : ""}>
            {t("audit")}
          </a>
        </nav>
        <div className="sidebar-footer">
          <div className="user-info">
            <strong>{me?.username}</strong>
            <span>{me?.role}</span>
          </div>
          <button className="ghost" onClick={logout}>
            {t("logout")}
          </button>
        </div>
      </aside>

      <main className="content">
        <header className="page-header">
          <div>
            <p className="eyebrow">{t("operations")}</p>
            <h1>{pageTitle}</h1>
          </div>
          <div className="header-actions">
            <button className="secondary" onClick={toggleTheme}>
              {theme === "dark" ? "☀️" : "🌙"}
            </button>
            <button className="secondary" onClick={toggleLang}>
              {lang === "en" ? "中" : "En"}
            </button>
            <button className="secondary" disabled={loading} onClick={() => void refreshAll()}>
              {t("refresh")}
            </button>
          </div>
        </header>
        <div className="content-body">{children}</div>
      </main>
    </div>
  );
}
