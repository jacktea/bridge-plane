import { Agent } from "../types";
import { translations } from "../i18n";

export function getAgentByID(agents: Agent[], agentID: string) {
  return agents.find((agent) => agent.id === agentID);
}

export function getBindAddress(agent?: Agent) {
  return agent?.bindAddr || "0.0.0.0";
}

export function getAccessAddress(agent: Agent | undefined, localPort: number, t: (key: keyof typeof translations.en) => string) {
  if (!localPort) {
    return "-";
  }
  if (!agent?.advertiseAddr) {
    return t('notConfigured');
  }
  return `${agent.advertiseAddr}:${localPort}`;
}
