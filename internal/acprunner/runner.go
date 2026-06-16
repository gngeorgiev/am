// Package acprunner implements am's terminal bridge to ACP agents.
package acprunner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	acp "github.com/coder/acp-go-sdk"
	"github.com/gngeorgiev/am/internal/version"
)

type Options struct {
	Mode            string
	SessionID       string
	ParentSessionID string
	Cwd             string
	AgentCommand    []string
	In              io.Reader
	Out             io.Writer
	Err             io.Writer
}

func Run(ctx context.Context, opts Options) error {
	if opts.In == nil {
		opts.In = os.Stdin
	}
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if opts.Err == nil {
		opts.Err = os.Stderr
	}
	if opts.Cwd == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		opts.Cwd = wd
	}
	if len(opts.AgentCommand) == 0 {
		return errors.New("missing ACP agent command")
	}

	cmd := exec.CommandContext(ctx, opts.AgentCommand[0], opts.AgentCommand[1:]...)
	cmd.Dir = opts.Cwd
	cmd.Stderr = opts.Err
	agentIn, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("agent stdin: %w", err)
	}
	agentOut, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("agent stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ACP agent: %w", err)
	}
	defer func() {
		_ = agentIn.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	client := &terminalClient{cwd: opts.Cwd, out: opts.Out}
	conn := acp.NewClientSideConnection(client, agentIn, agentOut)
	if _, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientInfo: &acp.Implementation{
			Name:    "am",
			Version: version.Commit,
		},
		ClientCapabilities: acp.ClientCapabilities{
			Fs: acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true},
		},
	}); err != nil {
		return fmt.Errorf("initialize ACP agent: %w", err)
	}

	sessionID, err := openSession(ctx, conn, opts)
	if err != nil {
		return err
	}
	fmt.Fprintf(opts.Out, "ACP session: %s\n", sessionID)
	fmt.Fprintln(opts.Out, "❯")

	scanner := bufio.NewScanner(opts.In)
	for scanner.Scan() {
		prompt := strings.TrimSpace(scanner.Text())
		if prompt == "" {
			fmt.Fprintln(opts.Out, "❯")
			continue
		}
		fmt.Fprintf(opts.Out, "\nuser: %s\n", prompt)
		if _, err := conn.Prompt(ctx, acp.PromptRequest{
			SessionId: acp.SessionId(sessionID),
			Prompt:    []acp.ContentBlock{acp.TextBlock(prompt)},
		}); err != nil {
			fmt.Fprintf(opts.Out, "\nACP prompt error: %v\n", err)
		}
		fmt.Fprintln(opts.Out, "\n❯")
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return nil
}

func openSession(ctx context.Context, conn *acp.ClientSideConnection, opts Options) (string, error) {
	switch opts.Mode {
	case "resume":
		if opts.SessionID != "" {
			_, err := conn.ResumeSession(ctx, acp.ResumeSessionRequest{
				SessionId:  acp.SessionId(opts.SessionID),
				Cwd:        opts.Cwd,
				McpServers: []acp.McpServer{},
			})
			if err == nil {
				return opts.SessionID, nil
			}
		}
	case "new", "":
	default:
		return "", fmt.Errorf("unknown ACP mode %q", opts.Mode)
	}

	if opts.ParentSessionID != "" {
		resp, err := conn.UnstableForkSession(ctx, acp.UnstableForkSessionRequest{
			SessionId:  acp.SessionId(opts.ParentSessionID),
			Cwd:        opts.Cwd,
			McpServers: []acp.UnstableMcpServer{},
		})
		if err == nil {
			return string(resp.SessionId), nil
		}
	}

	resp, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: opts.Cwd, McpServers: []acp.McpServer{}})
	if err != nil {
		return "", fmt.Errorf("open ACP session: %w", err)
	}
	return string(resp.SessionId), nil
}

type terminalClient struct {
	cwd string
	out io.Writer
}

var _ acp.Client = (*terminalClient)(nil)

func (c *terminalClient) SessionUpdate(ctx context.Context, params acp.SessionNotification) error {
	u := params.Update
	switch {
	case u.AgentMessageChunk != nil:
		writeContent(c.out, u.AgentMessageChunk.Content)
	case u.AgentThoughtChunk != nil:
		fmt.Fprint(c.out, "\nthought: ")
		writeContent(c.out, u.AgentThoughtChunk.Content)
	case u.ToolCall != nil:
		fmt.Fprintf(c.out, "\ntool: %s [%s]\n", u.ToolCall.Title, u.ToolCall.Status)
	case u.ToolCallUpdate != nil:
		status := ""
		if u.ToolCallUpdate.Status != nil {
			status = string(*u.ToolCallUpdate.Status)
		}
		fmt.Fprintf(c.out, "\ntool update: %s [%s]\n", u.ToolCallUpdate.ToolCallId, status)
	case u.Plan != nil:
		fmt.Fprintln(c.out, "\nplan updated")
	case u.CurrentModeUpdate != nil:
		fmt.Fprintln(c.out, "\nmode updated")
	case u.ConfigOptionUpdate != nil:
		fmt.Fprintln(c.out, "\nconfig updated")
	case u.AvailableCommandsUpdate != nil:
		fmt.Fprintln(c.out, "\ncommands updated")
	}
	return nil
}

func writeContent(w io.Writer, content acp.ContentBlock) {
	switch {
	case content.Text != nil:
		fmt.Fprint(w, content.Text.Text)
	case content.ResourceLink != nil:
		fmt.Fprintf(w, "\nresource: %s\n", content.ResourceLink.Uri)
	case content.Resource != nil:
		fmt.Fprintln(w, "\nresource content")
	case content.Image != nil:
		fmt.Fprintln(w, "\n[image]")
	case content.Audio != nil:
		fmt.Fprintln(w, "\n[audio]")
	}
}

func (c *terminalClient) ReadTextFile(ctx context.Context, params acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	path, err := c.cleanPath(params.Path)
	if err != nil {
		return acp.ReadTextFileResponse{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return acp.ReadTextFileResponse{}, err
	}
	content := string(data)
	if params.Line != nil || params.Limit != nil {
		lines := strings.Split(content, "\n")
		start := 0
		if params.Line != nil && *params.Line > 1 {
			start = *params.Line - 1
		}
		if start > len(lines) {
			start = len(lines)
		}
		end := len(lines)
		if params.Limit != nil && *params.Limit >= 0 && start+*params.Limit < end {
			end = start + *params.Limit
		}
		content = strings.Join(lines[start:end], "\n")
	}
	return acp.ReadTextFileResponse{Content: content}, nil
}

func (c *terminalClient) WriteTextFile(ctx context.Context, params acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	path, err := c.cleanPath(params.Path)
	if err != nil {
		return acp.WriteTextFileResponse{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return acp.WriteTextFileResponse{}, err
	}
	if err := os.WriteFile(path, []byte(params.Content), 0o644); err != nil {
		return acp.WriteTextFileResponse{}, err
	}
	fmt.Fprintf(c.out, "\nwrote: %s\n", path)
	return acp.WriteTextFileResponse{}, nil
}

func (c *terminalClient) cleanPath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("path must be absolute: %s", path)
	}
	cwd, err := filepath.Abs(c.cwd)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(path)
	rel, err := filepath.Rel(cwd, clean)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path outside workspace: %s", path)
	}
	return clean, nil
}

func (c *terminalClient) RequestPermission(ctx context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	title := "permission requested"
	if params.ToolCall.Title != nil {
		title = *params.ToolCall.Title
	}
	fmt.Fprintf(c.out, "\n%s\n", title)
	return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeCancelled()}, nil
}

func (c *terminalClient) CreateTerminal(ctx context.Context, params acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, errors.New("ACP terminal requests are not supported by am acp-run")
}

func (c *terminalClient) KillTerminal(ctx context.Context, params acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, errors.New("ACP terminal requests are not supported by am acp-run")
}

func (c *terminalClient) TerminalOutput(ctx context.Context, params acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, errors.New("ACP terminal requests are not supported by am acp-run")
}

func (c *terminalClient) ReleaseTerminal(ctx context.Context, params acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, errors.New("ACP terminal requests are not supported by am acp-run")
}

func (c *terminalClient) WaitForTerminalExit(ctx context.Context, params acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, errors.New("ACP terminal requests are not supported by am acp-run")
}
