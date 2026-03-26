import React from "react";
import { Connection, Agent } from "../../types";
import { translations } from "../../i18n";
import { getAgentByID, getBindAddress, getAccessAddress } from "../../utils/helpers";

interface DashboardProps {
  connections: Connection[];
  agents: Agent[];
  loading: boolean;
  t: (key: keyof typeof translations.en) => string;
  startConnection: (id: string) => Promise<void>;
  stopConnection: (id: string) => Promise<void>;
  editConnection: (id: string) => Promise<void>;
  deleteConnection: (id: string) => Promise<void>;
}

export function Dashboard({
  connections,
  agents,
  loading,
  t,
  startConnection,
  stopConnection,
  editConnection,
  deleteConnection,
}: DashboardProps) {
  const isActive = (status: string) => status === "starting" || status === "running" || status === "stopping";

  return (
    <>
      <div className="stats">
        <article>
          <span>{t("statsConnections")}</span>
          <strong>{connections.length}</strong>
        </article>
        <article>
          <span>{t("statsOnlineAgents")}</span>
          <strong>{agents.filter((agent) => agent.status === "online").length}</strong>
        </article>
        <article>
          <span>{t("statsRunningTunnels")}</span>
          <strong>{connections.filter((connection) => connection.status === "running").length}</strong>
        </article>
      </div>
      <section className="panel" style={{ padding: 0 }}>
        <table style={{ margin: 0 }}>
          <thead>
            <tr>
              <th>{t("colName")}</th>
              <th>{t("colAgent")}</th>
              <th>{t("colStatus")}</th>
              <th>{t("colBindAddr")}</th>
              <th>{t("colAccessAddr")}</th>
              <th>{t("colTarget")}</th>
              <th>{t("colAction")}</th>
            </tr>
          </thead>
          <tbody>
            {connections.map((connection) => {
              const agent = getAgentByID(agents, connection.agentId);
              const statusKey = ("status" + connection.status.charAt(0).toUpperCase() + connection.status.slice(1)) as keyof typeof translations.en;
              const displayStatus = t(statusKey) || connection.status;

              return (
                <tr key={connection.id}>
                  <td>
                    <div style={{ fontWeight: 600, marginBottom: "0.3rem" }}>{connection.name}</div>
                    <div className="mode-chip">{`${connection.transport || "tcp"} / ${connection.mode || "ssh"}`}</div>
                    {connection.target.label ? (
                      <div style={{ fontSize: "0.8rem", opacity: 0.7, marginTop: "0.3rem" }}>{connection.target.label}</div>
                    ) : null}
                  </td>
                  <td>{agent?.name || connection.agentId}</td>
                  <td>
                    <span className={`status ${connection.status}`}>{displayStatus}</span>
                  </td>
                  <td style={{ fontFamily: "monospace" }}>{connection.localPort ? `${getBindAddress(agent)}:${connection.localPort}` : "-"}</td>
                  <td style={{ fontFamily: "monospace" }}>{getAccessAddress(agent, connection.localPort, t)}</td>
                  <td style={{ fontFamily: "monospace" }}>
                    {connection.target.host}:{connection.target.port}
                  </td>
                  <td>
                    <div className="actions">
                      {!isActive(connection.status) ? (
                        <button disabled={loading} onClick={() => void startConnection(connection.id)}>
                          {t("actionStart")}
                        </button>
                      ) : (
                        <button className="secondary" disabled={loading} onClick={() => void stopConnection(connection.id)}>
                          {t("actionStop")}
                        </button>
                      )}
                      <button className="ghost" disabled={loading} onClick={() => void editConnection(connection.id)}>
                        {t("actionEdit")}
                      </button>
                      <button className="ghost" style={{ color: "var(--danger)" }} disabled={loading} onClick={() => void deleteConnection(connection.id)}>
                        {t("actionDelete")}
                      </button>
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </section>
    </>
  );
}
