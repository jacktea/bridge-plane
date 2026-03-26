import React from "react";
import { AuditLog } from "../../types";
import { translations, Language } from "../../i18n";

interface AuditProps {
  auditLogs: AuditLog[];
  lang: Language;
  t: (key: keyof typeof translations.en) => string;
}

export function Audit({ auditLogs, lang, t }: AuditProps) {
  return (
    <section className="panel" style={{ padding: 0 }}>
      <table style={{ margin: 0 }}>
        <thead>
          <tr>
            <th>{t("colTime")}</th>
            <th>{t("colUser")}</th>
            <th>{t("colAction")}</th>
            <th>{t("colTarget")}</th>
          </tr>
        </thead>
        <tbody>
          {auditLogs.map((entry, index) => (
            <tr key={`${entry.time}-${index}`}>
              <td style={{ color: "var(--muted)", fontSize: "0.85rem" }}>
                {new Date(entry.time).toLocaleString(lang === "zh" ? "zh-CN" : "en-US")}
              </td>
              <td style={{ fontWeight: 600 }}>{entry.userId}</td>
              <td>
                <span className="mode-chip" style={{ marginTop: 0 }}>{entry.action}</span>
              </td>
              <td style={{ fontFamily: "monospace" }}>{entry.target}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
