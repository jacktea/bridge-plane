import React from "react";
import { Agent } from "../../types";
import { translations, Language } from "../../i18n";

interface AgentsProps {
  agents: Agent[];
  lang: Language;
  loading: boolean;
  canDeleteAgents: boolean;
  t: (key: keyof typeof translations.en) => string;
  deleteAgent: (id: string) => Promise<void>;
}

export function Agents({ agents, lang, loading, canDeleteAgents, t, deleteAgent }: AgentsProps) {
  return (
    <section className="panel" style={{ padding: 0 }}>
      <table style={{ margin: 0 }}>
        <thead>
          <tr>
            <th>{t("colId")}</th>
            <th>{t("colName")}</th>
            <th>{t("colVersion")}</th>
            <th>{t("colAdvertise")}</th>
            <th>{t("colBindAddr")}</th>
            <th>{t("colStatus")}</th>
            <th>{t("colLastSeen")}</th>
            <th>{t("colAction")}</th>
          </tr>
        </thead>
        <tbody>
          {agents.map((agent) => {
            const statusKey = ("status" + agent.status.charAt(0).toUpperCase() + agent.status.slice(1)) as keyof typeof translations.en;
            const displayStatus = t(statusKey) || agent.status;
            return (
              <tr key={agent.id}>
                <td style={{ fontFamily: "monospace", fontSize: "0.8rem", color: "var(--muted)" }}>{agent.id.slice(0, 8)}...</td>
                <td style={{ fontWeight: 600 }}>{agent.name}</td>
                <td style={{ fontFamily: "monospace" }}>{agent.version}</td>
                <td style={{ fontFamily: "monospace" }}>
                  {agent.advertiseAddr || <span style={{ color: "var(--muted)" }}>{t("notConfigured")}</span>}
                </td>
                <td style={{ fontFamily: "monospace" }}>{agent.bindAddr || "0.0.0.0"}</td>
                <td>
                  <span className={`status ${agent.status}`}>{displayStatus}</span>
                </td>
                <td style={{ color: "var(--muted)", fontSize: "0.85rem" }}>
                  {new Date(agent.lastSeen).toLocaleString(lang === "zh" ? "zh-CN" : "en-US")}
                </td>
                <td>
                  {canDeleteAgents && agent.status === "offline" ? (
                    <button className="ghost" style={{ color: "var(--danger)" }} disabled={loading} onClick={() => void deleteAgent(agent.id)}>
                      {t("actionDelete")}
                    </button>
                  ) : (
                    <span style={{ color: "var(--muted)" }}>-</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </section>
  );
}
