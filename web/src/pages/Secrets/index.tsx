import React, { FormEvent, useState } from "react";
import { Secret } from "../../types";
import { translations, Language } from "../../i18n";

interface SecretsProps {
  secrets: Secret[];
  loading: boolean;
  lang: Language;
  t: (key: keyof typeof translations.en) => string;
  createSecret: (payload: any) => Promise<void>;
  deleteSecret: (id: string) => Promise<void>;
}

export function Secrets({ secrets, loading, lang, t, createSecret, deleteSecret }: SecretsProps) {
  const [secretPrivateKey, setSecretPrivateKey] = useState<string>("");
  const [secretPassphrase, setSecretPassphrase] = useState<string>("");

  const handleSecretFileUpload = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) {
      return;
    }
    setSecretPrivateKey(await file.text());
  };

  const handleCreateSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    await createSecret({
      name: String(form.get("secretName") || ""),
      type: "ssh_private_key",
      privateKey: secretPrivateKey,
      passphrase: secretPassphrase,
    });
    setSecretPrivateKey("");
    setSecretPassphrase("");
  };

  return (
    <>
      <section className="panel">
        <h3>{t("createSecret")}</h3>
        <p className="eyebrow" style={{ marginBottom: "1rem" }}>
          {t("secretManagement")}
        </p>
        <form className="grid-form" onSubmit={handleCreateSubmit}>
          <label>
            {t("secretName")}
            <input name="secretName" placeholder="bastion-key-prod" required />
          </label>
          <label>
            {t("uploadKeyFile")}
            <input type="file" accept="*" onChange={(event) => void handleSecretFileUpload(event)} />
          </label>
          <label style={{ gridColumn: "1 / -1" }}>
            {t("privateKey")}
            <textarea
              name="privateKey"
              rows={10}
              value={secretPrivateKey}
              onChange={(event) => setSecretPrivateKey(event.target.value)}
              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
              required
            />
          </label>
          <label>
            {t("passphrase")}
            <input
              name="passphrase"
              type="password"
              value={secretPassphrase}
              onChange={(event) => setSecretPassphrase(event.target.value)}
            />
          </label>
          <div className="form-actions">
            <button disabled={loading} type="submit">
              {loading ? t("saving") : t("createSecret")}
            </button>
          </div>
        </form>
      </section>

      <section className="panel" style={{ padding: 0 }}>
        <table style={{ margin: 0 }}>
          <thead>
            <tr>
              <th>{t("colName")}</th>
              <th>{t("colType")}</th>
              <th>{t("colCreatedAt")}</th>
              <th>{t("colAction")}</th>
            </tr>
          </thead>
          <tbody>
            {secrets.map((secret) => (
              <tr key={secret.id}>
                <td style={{ fontWeight: 600 }}>{secret.name}</td>
                <td style={{ fontFamily: "monospace" }}>{secret.type}</td>
                <td style={{ color: "var(--muted)", fontSize: "0.85rem" }}>
                  {new Date(secret.createdAt).toLocaleString(lang === "zh" ? "zh-CN" : "en-US")}
                </td>
                <td>
                  <div className="actions">
                    <button
                      className="ghost"
                      style={{ color: "var(--danger)" }}
                      disabled={loading}
                      onClick={() => void deleteSecret(secret.id)}
                    >
                      {t("actionDelete")}
                    </button>
                  </div>
                </td>
              </tr>
            ))}
            {secrets.length === 0 ? (
              <tr>
                <td colSpan={4} style={{ color: "var(--muted)" }}>
                  {t("noSecrets")}
                </td>
              </tr>
            ) : null}
          </tbody>
        </table>
      </section>
    </>
  );
}
