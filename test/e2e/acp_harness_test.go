package e2e

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

func TestACPHarnessSessionEndToEnd(t *testing.T) {
	if os.Getenv("AM_ACP_E2E_AGENT") == "1" {
		runACPE2EAgent(t)
		return
	}

	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	writeACPE2EConfig(t, configDir)

	sess := NewTmuxSession(t, "am-acp-session", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("c")
	if !sess.WaitForContent("INSERT", 5*time.Second) {
		t.Fatalf("expected INSERT mode after creating ACP session, got:\n%s", sess.CapturePane())
	}
	if !sess.WaitForContent("ACP session: acp-e2e-session", 10*time.Second) {
		t.Fatalf("ACP bridge did not open a session, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("AM_ACP_E2E_TRIGGER")
	sess.SendSpecialKey("Enter")
	if !sess.WaitForContent("AM_ACP_E2E_RESPONSE: OK", 10*time.Second) {
		t.Fatalf("ACP agent did not answer through the TUI, got:\n%s", sess.CapturePane())
	}
}

func writeACPE2EConfig(t *testing.T, configDir string) {
	t.Helper()
	command := fmt.Sprintf("%s -test.run ^TestACPHarnessSessionEndToEnd$", os.Args[0])
	writeConfig(t, configDir, fmt.Sprintf(`
[general]
default_harness = "acp-e2e"

[harnesses.acp-e2e]
provider = "acp"
command = %q
env = { AM_ACP_E2E_AGENT = "1" }

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`, command))
}

func runACPE2EAgent(t *testing.T) {
	t.Helper()
	agent := &acpE2EAgent{}
	conn := acp.NewAgentSideConnection(agent, os.Stdout, os.Stdin)
	agent.conn = conn
	<-conn.Done()
}

type acpE2EAgent struct {
	conn *acp.AgentSideConnection
}

var _ acp.Agent = (*acpE2EAgent)(nil)

func (a *acpE2EAgent) Initialize(ctx context.Context, params acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{
		ProtocolVersion:   acp.ProtocolVersionNumber,
		AgentCapabilities: acp.AgentCapabilities{},
	}, nil
}

func (a *acpE2EAgent) NewSession(ctx context.Context, params acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return acp.NewSessionResponse{SessionId: acp.SessionId("acp-e2e-session")}, nil
}

func (a *acpE2EAgent) ResumeSession(ctx context.Context, params acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, nil
}

func (a *acpE2EAgent) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	text := ""
	if len(params.Prompt) > 0 && params.Prompt[0].Text != nil {
		text = params.Prompt[0].Text.Text
	}
	response := "AM_ACP_E2E_ECHO: " + text
	if strings.Contains(text, "AM_ACP_E2E_TRIGGER") {
		response = "AM_ACP_E2E_RESPONSE: OK"
	}
	if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: params.SessionId,
		Update:    acp.UpdateAgentMessageText(response),
	}); err != nil {
		return acp.PromptResponse{}, err
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func (a *acpE2EAgent) Authenticate(ctx context.Context, params acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, nil
}

func (a *acpE2EAgent) Logout(ctx context.Context, params acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, nil
}

func (a *acpE2EAgent) Cancel(ctx context.Context, params acp.CancelNotification) error {
	return nil
}

func (a *acpE2EAgent) CloseSession(ctx context.Context, params acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	return acp.CloseSessionResponse{}, nil
}

func (a *acpE2EAgent) ListSessions(ctx context.Context, params acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, nil
}

func (a *acpE2EAgent) SetSessionConfigOption(ctx context.Context, params acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	return acp.SetSessionConfigOptionResponse{}, nil
}

func (a *acpE2EAgent) SetSessionMode(ctx context.Context, params acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, nil
}
