package main

import "testing"

func TestResolveAgentIDUsesConfiguredID(t *testing.T) {
	if got := resolveAgentID("custom-id", "edge-agent"); got != "custom-id" {
		t.Fatalf("expected configured id to win, got %q", got)
	}
}

func TestResolveAgentIDIsStableForSameInputs(t *testing.T) {
	first := resolveAgentID("", "edge-agent")
	second := resolveAgentID("", "edge-agent")
	if first != second {
		t.Fatalf("expected stable generated id, got %q and %q", first, second)
	}
	if first == "" {
		t.Fatalf("expected non-empty generated id")
	}
}

func TestSanitizeIDComponent(t *testing.T) {
	if got := sanitizeIDComponent("Host Name_01"); got != "host-name-01" {
		t.Fatalf("unexpected sanitized value %q", got)
	}
}
