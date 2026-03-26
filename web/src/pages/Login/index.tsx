import React, { FormEvent, useState } from "react";
import { translations, Language } from "../../i18n";
import { api } from "../../api";

interface LoginProps {
  lang: Language;
  theme: "light" | "dark";
  t: (key: keyof typeof translations.en) => string;
  toggleLang: () => void;
  toggleTheme: () => void;
  onLoginSuccess: (token: string) => void;
}

export function Login({ lang, theme, t, toggleLang, toggleTheme, onLoginSuccess }: LoginProps) {
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState("");

  async function handleLogin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    try {
      setLoading(true);
      const result = await api<{ token: string }>("/api/login", "POST", {
        username: String(form.get("username") || ""),
        password: String(form.get("password") || ""),
      });
      onLoginSuccess(result.token);
    } catch (error) {
      setMessage(error instanceof Error ? error.message : t("loginFailed"));
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="auth-shell">
      <div className="auth-container">
        <div className="hero-content">
          <p className="eyebrow">{t("appTitle")}</p>
          <h1>{t("heroDescription")}</h1>
          <p className="lede">{t("heroSubtitle")}</p>
        </div>
        <form className="login-card" onSubmit={handleLogin}>
          <h2>{t("signIn")}</h2>
          <label>
            {t("username")}
            <input name="username" defaultValue="admin" />
          </label>
          <label>
            {t("password")}
            <input name="password" type="password" defaultValue="admin123" />
          </label>
          <button disabled={loading} type="submit">
            {loading ? t("signingIn") : t("login")}
          </button>
          {message ? <p className="banner error">{message}</p> : null}
          <div style={{ display: "flex", gap: "0.5rem", marginTop: "0.5rem" }}>
            <button type="button" className="ghost" onClick={toggleLang}>
              {lang === "en" ? "🇨🇳 中文" : "🇺🇸 English"}
            </button>
            <button type="button" className="ghost" onClick={toggleTheme}>
              {theme === "dark" ? t("themeLight") : t("themeDark")}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
