package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/harness"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
	"github.com/gngeorgiev/am/internal/state"
	"github.com/gngeorgiev/am/internal/tui"
	"github.com/spf13/cobra"
)

var globalMode bool

type teaSender interface {
	Send(tea.Msg)
}

var rootCmd = &cobra.Command{
	Use:   "am",
	Short: "Tree-structured Claude Code session manager",
	Long:  "A TUI tool for managing Claude Code sessions in a branching tree structure.",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTUI()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().BoolVar(&globalMode, "global", false, "Global mode: show all running am instances")
	rootCmd.AddCommand(newCmd)
	rootCmd.AddCommand(forkCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(deleteCmd)
	rootCmd.AddCommand(renameCmd)
	rootCmd.AddCommand(attachCmd)
}

func runTUI() error {
	if globalMode {
		return runGlobalTUI()
	}

	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	// Detect terminal colors before the daemon starts (it inherits
	// AM_TERM_FG/AM_TERM_BG env vars for accurate color query responses).
	colors := pty.DetectTermColors()
	pty.SetTermColorEnv(colors)

	client, err := daemon.EnsureDaemon(workDir)
	if err != nil {
		return fmt.Errorf("connect to daemon: %w", err)
	}

	cfg, err := client.GetConfig()
	if err != nil {
		return fmt.Errorf("get daemon config: %w", err)
	}

	store, err := state.NewStore(workDir)
	if err != nil {
		return fmt.Errorf("create store: %w", err)
	}

	tree, err := store.LoadOrCreate()
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}

	// Write state file if absent so global mode can discover this project.
	if !store.Exists() {
		if err := store.Save(tree); err != nil {
			return fmt.Errorf("save initial state: %w", err)
		}
	}

	mgr := daemon.NewRemoteManager(client, workDir)

	// Restore configured sessions. Use actual terminal size so sessions don't
	// start with wrong dimensions.
	initWidth, initHeight := 120, 40
	if w, h, err := getTerminalSize(); err == nil {
		treePaneWidth := cfg.General.TreePaneWidth + 1 // +1 for divider
		initWidth = w - treePaneWidth
		initHeight = h - 1 // status bar
	}
	running := make(map[model.NodeID]bool)
	for _, id := range mgr.RunningIDs() {
		running[id] = true
	}
	restoreStartupSessions(cfg, tree, mgr, running, initWidth, initHeight)

	app := tui.NewApp(tree, store, cfg, mgr)

	// Set running indicators.
	for id := range running {
		app.SetRunning(id, true)
	}
	p := tea.NewProgram(app)

	// Forward daemon events to bubbletea.
	go func() {
		for evt := range mgr.Events() {
			forwardDaemonEvent(p, evt)
		}
	}()

	_, err = p.Run()
	return err
}

func restoreStartupSessions(cfg *config.Config, tree *model.Tree, mgr pty.SessionManager, running map[model.NodeID]bool, width, height int) {
	if cfg == nil || tree == nil || mgr == nil {
		return
	}
	if running == nil {
		running = make(map[model.NodeID]bool)
	}
	targets := startupRestoreTargets(cfg.General.RestoreOnStartup, tree)
	if len(targets) == 0 {
		return
	}
	launchers := harness.NewLaunchers(cfg)
	for _, node := range targets {
		if node == nil || !node.HasHistory || node.ManualStopped || running[node.ID] {
			continue
		}
		l := launchers[node.ToolOrDefault()]
		if l == nil {
			l = launchers[cfg.General.DefaultHarness]
		}
		if l == nil {
			continue
		}
		cmd := l.ResumeSession(node.SessionID, node.WorkDir)
		if err := mgr.Launch(node.ID, width, height, cmd.Path, cmd.Args[1:], cmd.Dir, &pty.LaunchOptions{Env: cmd.Env}); err != nil {
			continue
		}
		running[node.ID] = true
	}
}

func startupRestoreTargets(mode string, tree *model.Tree) []*model.TreeNode {
	if tree == nil {
		return nil
	}
	switch mode {
	case config.RestoreOnStartupNone:
		return nil
	case config.RestoreOnStartupActive:
		node, ok := tree.Find(tree.Active)
		if !ok || !node.IsRunnable() {
			return nil
		}
		return []*model.TreeNode{node}
	default:
		return tree.SessionNodes()
	}
}

// runGlobalTUI discovers all projects visible to the daemon, builds a unified tree, and
// launches a TUI that can interact with sessions across all projects. Enter on
// a project group node switches the tmux client to that project's session.
func runGlobalTUI() error {
	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	client, err := daemon.EnsureDaemon(workDir)
	if err != nil {
		return fmt.Errorf("connect to daemon: %w", err)
	}
	defer client.Close()

	cfg, err := client.GetConfig()
	if err != nil {
		return fmt.Errorf("get daemon config: %w", err)
	}

	projects, err := daemon.DiscoverAll()
	if err != nil {
		return fmt.Errorf("discover daemon projects: %w", err)
	}

	result, err := tui.BuildGlobalTree(projects)
	if err != nil {
		return fmt.Errorf("build global tree: %w", err)
	}

	// Connect to the daemon for each project. Projects whose connection fails
	// are silently skipped — their tree nodes will fall through to the noop manager.
	managers := make(map[string]*daemon.RemoteManager)
	for prefix, proj := range result.Prefixes {
		client, err := daemon.Dial(proj.SocketPath)
		if err != nil {
			continue
		}
		managers[prefix] = daemon.NewRemoteManager(client, proj.WorkDir)
	}

	// Build the multiplexing session manager.
	mgrMap := make(map[string]pty.SessionManager)
	for prefix, mgr := range managers {
		mgrMap[prefix] = mgr
	}
	mux := tui.NewMultiplexSessionManager(mgrMap)

	app := tui.NewGlobalApp(result.Tree, cfg, mux)

	// Set running indicators for all sessions across all projects.
	for _, id := range mux.RunningIDs() {
		app.SetRunning(id, true)
	}

	p := tea.NewProgram(app)

	// Forward global daemon-owned config changes once; project event loops
	// below focus on per-session events.
	go func() {
		for evt := range client.Events() {
			forwardGlobalConfigEvent(p, evt)
		}
	}()

	// Forward events from all daemon connections to bubbletea.
	for prefix, mgr := range managers {
		go func() {
			for evt := range mgr.Events() {
				forwardGlobalProjectEvent(p, prefix, evt)
			}
		}()
	}

	_, err = p.Run()
	return err
}

func forwardDaemonEvent(sender teaSender, evt daemon.Event) {
	switch evt.Type {
	case daemon.EventTitleChanged:
		var d daemon.TitleChangedData
		if json.Unmarshal(evt.Data, &d) == nil {
			sender.Send(tui.TermTitleMsg{NodeID: d.NodeID, Title: d.Title})
		}
	case daemon.EventSessionOutput:
		var d daemon.SessionOutputData
		if json.Unmarshal(evt.Data, &d) == nil {
			sender.Send(tui.SessionOutputMsg{
				NodeID:               d.NodeID,
				Text:                 d.Text,
				EventKind:            d.EventKind,
				EventText:            d.EventText,
				HarnessStatus:        d.HarnessStatus,
				HarnessActive:        d.HarnessActive,
				HarnessActivityKnown: true,
			})
		}
	case daemon.EventSessionStatus:
		var d daemon.SessionStatusData
		if json.Unmarshal(evt.Data, &d) == nil {
			sender.Send(tui.SessionStatusMsg{NodeID: d.NodeID, Status: d.Status})
		}
	case daemon.EventSessionExited:
		var d daemon.SessionExitedData
		if json.Unmarshal(evt.Data, &d) == nil {
			sender.Send(tui.SessionExitedMsg{NodeID: d.NodeID})
		}
	case daemon.EventSessionInvalid:
		var d daemon.SessionExitedData
		if json.Unmarshal(evt.Data, &d) == nil {
			sender.Send(tui.SessionInvalidMsg{NodeID: d.NodeID})
		}
	case daemon.EventConfigChanged:
		var d daemon.ConfigChangedData
		if json.Unmarshal(evt.Data, &d) == nil {
			sender.Send(tui.ConfigChangedMsg{Config: d.Config})
		}
	case daemon.EventQueueChanged:
		var d daemon.QueueChangedData
		if json.Unmarshal(evt.Data, &d) == nil {
			sender.Send(tui.QueueChangedMsg{Messages: d.Messages, Claims: queueClaimsToTUI(d.Claims, "")})
		}
	}
}

func forwardGlobalConfigEvent(sender teaSender, evt daemon.Event) {
	if evt.Type != daemon.EventConfigChanged {
		return
	}
	var d daemon.ConfigChangedData
	if json.Unmarshal(evt.Data, &d) == nil {
		sender.Send(tui.ConfigChangedMsg{Config: d.Config})
	}
}

func forwardGlobalProjectEvent(sender teaSender, prefix string, evt daemon.Event) {
	switch evt.Type {
	case daemon.EventTitleChanged:
		var d daemon.TitleChangedData
		if json.Unmarshal(evt.Data, &d) == nil {
			globalID := model.NodeID(prefix + "_" + string(d.NodeID))
			sender.Send(tui.TermTitleMsg{NodeID: globalID, Title: d.Title})
		}
	case daemon.EventSessionOutput:
		var d daemon.SessionOutputData
		if json.Unmarshal(evt.Data, &d) == nil {
			globalID := model.NodeID(prefix + "_" + string(d.NodeID))
			sender.Send(tui.SessionOutputMsg{
				NodeID:               globalID,
				Text:                 d.Text,
				EventKind:            d.EventKind,
				EventText:            d.EventText,
				HarnessStatus:        d.HarnessStatus,
				HarnessActive:        d.HarnessActive,
				HarnessActivityKnown: true,
			})
		}
	case daemon.EventSessionStatus:
		var d daemon.SessionStatusData
		if json.Unmarshal(evt.Data, &d) == nil {
			globalID := model.NodeID(prefix + "_" + string(d.NodeID))
			sender.Send(tui.SessionStatusMsg{NodeID: globalID, Status: d.Status})
		}
	case daemon.EventSessionExited:
		var d daemon.SessionExitedData
		if json.Unmarshal(evt.Data, &d) == nil {
			globalID := model.NodeID(prefix + "_" + string(d.NodeID))
			sender.Send(tui.SessionExitedMsg{NodeID: globalID})
		}
	case daemon.EventSessionInvalid:
		var d daemon.SessionExitedData
		if json.Unmarshal(evt.Data, &d) == nil {
			globalID := model.NodeID(prefix + "_" + string(d.NodeID))
			sender.Send(tui.SessionInvalidMsg{NodeID: globalID})
		}
	case daemon.EventQueueChanged:
		var d daemon.QueueChangedData
		if json.Unmarshal(evt.Data, &d) == nil {
			messages := make(map[model.NodeID]string, len(d.Messages))
			for nodeID, msg := range d.Messages {
				messages[model.NodeID(prefix+"_"+string(nodeID))] = msg
			}
			sender.Send(tui.QueueChangedMsg{Messages: messages, Claims: queueClaimsToTUI(d.Claims, prefix+"_")})
		}
	}
}

func queueClaimsToTUI(claims []daemon.QueueClaimData, prefix string) []tui.QueueClaimMsg {
	out := make([]tui.QueueClaimMsg, 0, len(claims))
	for _, claim := range claims {
		out = append(out, tui.QueueClaimMsg{
			NodeID:    model.NodeID(prefix + string(claim.NodeID)),
			TargetID:  model.NodeID(prefix + string(claim.TargetID)),
			Message:   claim.Message,
			ClaimedAt: claim.ClaimedAt,
		})
	}
	return out
}

func getTerminalSize() (int, int, error) {
	return term.GetSize(os.Stdout.Fd())
}
