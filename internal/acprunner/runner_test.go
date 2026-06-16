package acprunner

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestRunTalksToACPAgent(t *testing.T) {
	if os.Getenv("AM_ACP_FAKE_AGENT") == "1" {
		runFakeACPAgent(t)
		return
	}

	t.Setenv("AM_ACP_FAKE_AGENT", "1")
	var out, errOut bytes.Buffer
	err := Run(context.Background(), Options{
		Mode:         "new",
		Cwd:          t.TempDir(),
		AgentCommand: []string{os.Args[0], "-test.run", "^TestRunTalksToACPAgent$"},
		In:           strings.NewReader("hello acp\n"),
		Out:          &out,
		Err:          &errOut,
	})
	if err != nil {
		t.Fatalf("Run returned error: %v\nstderr:\n%s", err, errOut.String())
	}

	output := out.String()
	for _, want := range []string{
		"ACP session: fake-session",
		"user: hello acp",
		"agent heard: hello acp",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("expected output to contain %q, got:\n%s", want, output)
		}
	}
}

func TestTerminalClientCleanPath(t *testing.T) {
	root := t.TempDir()
	client := &terminalClient{cwd: root}

	inside := filepath.Join(root, "nested", "file.txt")
	got, err := client.cleanPath(inside)
	if err != nil {
		t.Fatalf("cleanPath rejected workspace path: %v", err)
	}
	if got != inside {
		t.Fatalf("expected cleaned path %q, got %q", inside, got)
	}

	if _, err := client.cleanPath(filepath.Join(root, "..", "outside.txt")); err == nil {
		t.Fatal("expected cleanPath to reject paths outside workspace")
	}
	if _, err := client.cleanPath("relative.txt"); err == nil {
		t.Fatal("expected cleanPath to reject relative paths")
	}
}

type fakeACPAgent struct {
	conn *acp.AgentSideConnection
}

var _ acp.Agent = (*fakeACPAgent)(nil)

func runFakeACPAgent(t *testing.T) {
	t.Helper()
	agent := &fakeACPAgent{}
	conn := acp.NewAgentSideConnection(agent, os.Stdout, os.Stdin)
	agent.conn = conn
	<-conn.Done()
}

func (a *fakeACPAgent) Initialize(ctx context.Context, params acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{
		ProtocolVersion:   acp.ProtocolVersionNumber,
		AgentCapabilities: acp.AgentCapabilities{},
	}, nil
}

func (a *fakeACPAgent) NewSession(ctx context.Context, params acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return acp.NewSessionResponse{SessionId: acp.SessionId("fake-session")}, nil
}

func (a *fakeACPAgent) ResumeSession(ctx context.Context, params acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, nil
}

func (a *fakeACPAgent) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	text := ""
	if len(params.Prompt) > 0 && params.Prompt[0].Text != nil {
		text = params.Prompt[0].Text.Text
	}
	err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: params.SessionId,
		Update:    acp.UpdateAgentMessageText("agent heard: " + text),
	})
	if err != nil {
		return acp.PromptResponse{}, err
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func (a *fakeACPAgent) Authenticate(ctx context.Context, params acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, errors.New("authenticate not implemented")
}

func (a *fakeACPAgent) Logout(ctx context.Context, params acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, errors.New("logout not implemented")
}

func (a *fakeACPAgent) Cancel(ctx context.Context, params acp.CancelNotification) error {
	return nil
}

func (a *fakeACPAgent) CloseSession(ctx context.Context, params acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	return acp.CloseSessionResponse{}, errors.New("close session not implemented")
}

func (a *fakeACPAgent) ListSessions(ctx context.Context, params acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, errors.New("list sessions not implemented")
}

func (a *fakeACPAgent) SetSessionConfigOption(ctx context.Context, params acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	return acp.SetSessionConfigOptionResponse{}, errors.New("set session config option not implemented")
}

func (a *fakeACPAgent) SetSessionMode(ctx context.Context, params acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, errors.New("set session mode not implemented")
}
