import React, { FormEvent, useMemo, useState } from "react";
import { translations } from "../../i18n";
import { Agent, Connection, Secret } from "../../types";

interface NewConnectionProps {
  agents: Agent[];
  secrets: Secret[];
  loading: boolean;
  t: (key: keyof typeof translations.en) => string;
  initialConnection?: Connection | null;
  submitLabel: string;
  title: string;
  onCancel?: () => void;
  onSubmit: (payload: any) => Promise<void>;
}

const KNOWN_SERVICE_LABELS = ["http", "https", "redis", "postgresql", "mysql", "smtp"] as const;

function defaultPortForLabel(label: string) {
  switch (label) {
    case "http":
      return 80;
    case "https":
      return 443;
    case "redis":
      return 6379;
    case "postgresql":
      return 5432;
    case "mysql":
      return 3306;
    case "smtp":
      return 25;
    default:
      return "";
  }
}

export function NewConnection({
  agents,
  secrets,
  loading,
  t,
  initialConnection,
  submitLabel,
  title,
  onCancel,
  onSubmit,
}: NewConnectionProps) {
  const initialLabel = initialConnection?.target.label || "http";
  const isKnownLabel = KNOWN_SERVICE_LABELS.includes(initialLabel as (typeof KNOWN_SERVICE_LABELS)[number]);
  const [connectionMode, setConnectionMode] = useState(initialConnection?.mode || "ssh");
  const [serviceLabel, setServiceLabel] = useState<string>(isKnownLabel ? initialLabel : "custom");
  const [customServiceLabel, setCustomServiceLabel] = useState<string>(isKnownLabel ? "" : initialLabel);
  const [targetPort, setTargetPort] = useState<number | "">(initialConnection?.target.port || defaultPortForLabel(initialLabel));
  const [authType, setAuthType] = useState<string>(initialConnection?.jump.authType || "password");
  const resolvedTargetLabel = useMemo(
    () => (serviceLabel === "custom" ? customServiceLabel.trim() : serviceLabel),
    [customServiceLabel, serviceLabel],
  );

  const handleServiceChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
    const val = e.target.value;
    setServiceLabel(val);
    if (val === "custom") {
      setTargetPort(initialConnection?.target.port || "");
      return;
    }
    setTargetPort(defaultPortForLabel(val));
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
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
        secretId: String(form.get("jumpSecretId") || ""),
      },
      target: {
        host: String(form.get("targetHost") || ""),
        port: Number(form.get("targetPort") || 0),
        label: resolvedTargetLabel,
      },
    };
    await onSubmit(payload);
  };

  return (
    <section className="panel">
      <h3>{title}</h3>
      <form className="grid-form" onSubmit={handleSubmit}>
        <h4 style={{ gridColumn: "1 / -1", margin: "0 0 -0.5rem", borderBottom: "1px solid var(--line)", paddingBottom: "0.5rem" }}>
          {t("groupBasic")}
        </h4>
        <label>
          {t("name")}
          <input name="name" required defaultValue={initialConnection?.name || ""} />
        </label>
        <label>
          {t("agent")}
          <select name="agentId" required defaultValue={initialConnection?.agentId || ""}>
            <option value="">{t("selectAgent")}</option>
            {agents.map((agent) => (
              <option key={agent.id} value={agent.id}>
                {agent.name} ({agent.status})
              </option>
            ))}
          </select>
        </label>
        <label>
          {t("localPort")}
          <input name="localPort" type="number" placeholder={t("localPortAutoHint")} defaultValue={initialConnection?.localPort ?? "0"} />
        </label>
        <label>
          {t("mode")}
          <select name="mode" value={connectionMode} onChange={(event) => setConnectionMode(event.target.value)}>
            <option value="ssh">ssh</option>
            <option value="direct">direct</option>
          </select>
        </label>
        <label>
          {t("serviceLabel")}
          <select name="serviceLabelSelect" value={serviceLabel} onChange={handleServiceChange}>
            <option value="http">http</option>
            <option value="https">https</option>
            <option value="redis">redis</option>
            <option value="postgresql">postgresql</option>
            <option value="mysql">mysql</option>
            <option value="smtp">smtp</option>
            <option value="custom">自定义 (Custom)</option>
          </select>
        </label>
        {serviceLabel === "custom" ? (
          <label>
            {t("serviceLabel")}
            <input value={customServiceLabel} onChange={(event) => setCustomServiceLabel(event.target.value)} required />
          </label>
        ) : null}
        {connectionMode === "ssh" ? (
          <>
            <h4 style={{ gridColumn: "1 / -1", margin: "1rem 0 -0.5rem", borderBottom: "1px solid var(--line)", paddingBottom: "0.5rem" }}>
              {t("groupSSH")}
            </h4>
            <label>
              {t("jumpHost")}
              <input name="jumpHost" placeholder="" required defaultValue={initialConnection?.jump.host || ""} />
            </label>
            <label>
              {t("jumpPort")}
              <input name="jumpPort" type="number" defaultValue={initialConnection?.jump.port || 22} required />
            </label>
            <label>
              {t("jumpUser")}
              <input name="jumpUser" placeholder="" required defaultValue={initialConnection?.jump.user || ""} />
            </label>
            <label>
              {t("authType")}
              <select name="authType" value={authType} onChange={(e) => setAuthType(e.target.value)}>
                <option value="password">password</option>
                <option value="key">key</option>
              </select>
            </label>
            {authType === "password" && (
              <label>
                {t("jumpPassword")}
                <input name="jumpPassword" type="password" placeholder="" defaultValue={initialConnection?.jump.password || ""} />
              </label>
            )}
            {authType === "key" && (
              <>
                <label>
                  {t("jumpSecret")}
                  <select name="jumpSecretId" required defaultValue={initialConnection?.jump.secretId || ""}>
                    <option value="">{t("selectSecret")}</option>
                    {secrets.map((secret) => (
                      <option key={secret.id} value={secret.id}>
                        {secret.name}
                      </option>
                    ))}
                  </select>
                </label>
                {secrets.length === 0 ? <div className="mode-note">{t("noSecrets")}</div> : null}
              </>
            )}
          </>
        ) : (
          <div className="mode-note">{t("directModeNote")}</div>
        )}
        <h4 style={{ gridColumn: "1 / -1", margin: "1rem 0 -0.5rem", borderBottom: "1px solid var(--line)", paddingBottom: "0.5rem" }}>
          {t("groupTarget")}
        </h4>
        <label>
          {t("targetHost")}
          <input name="targetHost" placeholder="10.0.0.15" required defaultValue={initialConnection?.target.host || ""} />
        </label>
        <label>
          {t("targetPort")}
          <input
            name="targetPort"
            type="number"
            placeholder="443"
            required
            value={targetPort}
            onChange={(e) => setTargetPort(e.target.value ? Number(e.target.value) : "")}
          />
        </label>
        <div className="form-actions">
          {onCancel ? (
            <button className="secondary" disabled={loading} type="button" onClick={onCancel}>
              {t("cancel")}
            </button>
          ) : null}
          <button disabled={loading} type="submit">
            {loading ? t("saving") : submitLabel}
          </button>
        </div>
      </form>
    </section>
  );
}
