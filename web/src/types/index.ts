export type User = {
  subject: string;
  username: string;
  role: string;
  kind: string;
};

export type Agent = {
  id: string;
  name: string;
  version: string;
  advertiseAddr?: string;
  bindAddr?: string;
  status: string;
  lastSeen: string;
  labels?: Record<string, string>;
};

export type Connection = {
  id: string;
  name: string;
  transport: string;
  mode: string;
  agentId: string;
  localPort: number;
  activeLocalPort: number;
  status: string;
  lastError?: string;
  jump: {
    host: string;
    port: number;
    user: string;
    authType: string;
    password?: string;
    keyPath?: string;
    secretId?: string;
  };
  target: {
    host: string;
    port: number;
    label?: string;
  };
};

export type AuditLog = {
  userId: string;
  action: string;
  target: string;
  time: string;
};

export type Secret = {
  id: string;
  name: string;
  type: string;
  createdAt: string;
  updatedAt: string;
};
