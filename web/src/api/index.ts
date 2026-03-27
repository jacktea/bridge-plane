const configuredApiBase = import.meta.env.VITE_API_BASE_URL?.trim();
const apiBase = configuredApiBase ? configuredApiBase.replace(/\/+$/, "") : resolveApiBase();

export async function api<T>(path: string, method = "GET", body?: unknown, token?: string): Promise<T> {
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

function resolveApiBase() {
  const pathname = window.location.pathname || "/";
  const normalized = pathname.replace(/\/index\.html$/, "").replace(/\/+$/, "");
  if (normalized === "") {
    return "";
  }
  return normalized;
}
