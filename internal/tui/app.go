package tui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/harness"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
	"github.com/gngeorgiev/am/internal/state"
	"github.com/gngeorgiev/am/internal/tool"
	"github.com/google/uuid"
)

// InputMode represents the current input handling mode.
type InputMode int

const (
	ModeNormal InputMode = iota
	ModePrefix
	ModeInsert
	ModeDialog
)

// App is the top-level bubbletea model.
type App struct {
	// Sub-components
	treeView  *TreeView
	statusBar *StatusBar
	dialog    *Dialog
	helpPopup *HelpPopup
	palette   *CommandPalette
	queueBox  *QueueBox

	// Core state
	tree        *model.Tree
	ptyManager  pty.SessionManager
	queueStore  queueBackend
	notifyStore notificationBackend
	statusStore sessionStatusBackend
	launchers   map[string]tool.Launcher
	store       *state.Store
	cfg         *config.Config
	keymap      *Keymap

	// UI state
	mode                  InputMode
	prevMode              InputMode // mode to restore after dialog
	width                 int
	height                int
	layout                Layout
	treeVisible           bool
	dirty                 bool // state needs saving
	quitting              bool
	scrollOffset          int        // lines scrolled up from bottom (0 = live view)
	lastScrollbackLen     int        // scrollback length when scroll position was last set
	selection             *Selection // active mouse text selection (nil = none)
	selectionPrevMode     InputMode  // mode to restore when selection is cleared
	sessionWatcher        *sessionWatcher
	pendingDelete         model.NodeID // node pending delete confirmation
	pendingWorktreeClean  *pendingWorktreeCleanState
	pendingWorktree       *pendingWorktreeState // pending worktree session creation
	pendingToolPick       *pendingToolPickState // pending tool selection for session creation
	pendingGroupParent    model.NodeID
	pendingMoveNode       model.NodeID
	pendingMoveCandidates []model.NodeID

	// titleCh receives terminal title changes from PTY callbacks.
	titleCh chan TermTitleMsg

	// pendingName accumulates first-line input for sessions awaiting a name.
	pendingName map[model.NodeID]*pendingNameState

	// queuedMessages holds messages to send when sessions become ready.
	queuedMessages   map[model.NodeID]string
	queueClaims      []QueueClaimMsg
	lastNotification map[model.NodeID]time.Time
	lastLocalInput   map[model.NodeID]localInputEcho

	// codexSyncTick counts ticks for throttled Codex session ID polling.
	codexSyncTick int

	// globalMode indicates this App is a global multi-project viewer.
	globalMode      bool
	pendingTmuxPick bool     // true when a tmux dir picker dialog is active
	tmuxPickerDirs  []string // workDir for each option in the picker (parallel to dialog options)
}

// NewApp creates a new App model.
func NewApp(tree *model.Tree, store *state.Store, cfg *config.Config, mgr pty.SessionManager) *App {
	keymap := NewKeymap(&cfg.Keys)
	sw := newSessionWatcher(tree.Nodes[tree.Root].WorkDir)
	// Watch worktree group dirs so session ID changes in worktrees are detected.
	if sw != nil {
		rootDir := tree.Nodes[tree.Root].WorkDir
		for _, node := range tree.Nodes {
			if node.IsGroup && node.WorkDir != "" && node.WorkDir != rootDir {
				sw.AddDir(node.WorkDir)
			}
		}
	}
	app := &App{
		treeView:         NewTreeView(tree, cfg),
		statusBar:        NewStatusBar(cfg),
		tree:             tree,
		ptyManager:       mgr,
		queueStore:       queueBackendFor(mgr),
		notifyStore:      notificationBackendFor(mgr),
		statusStore:      sessionStatusBackendFor(mgr),
		launchers:        buildLaunchers(cfg),
		store:            store,
		cfg:              cfg,
		keymap:           keymap,
		mode:             ModeNormal,
		treeVisible:      true,
		titleCh:          make(chan TermTitleMsg, 16),
		pendingName:      make(map[model.NodeID]*pendingNameState),
		queuedMessages:   make(map[model.NodeID]string),
		lastNotification: make(map[model.NodeID]time.Time),
		lastLocalInput:   make(map[model.NodeID]localInputEcho),
		sessionWatcher:   sw,
	}
	app.refreshQueuedMessages()
	app.syncQueueTree()
	app.refreshSessionStatuses()
	return app
}

// NewGlobalApp creates an App for global mode, connected to all projects.
// via the given multiplexing session manager.
func NewGlobalApp(tree *model.Tree, cfg *config.Config, mgr pty.SessionManager) *App {
	keymap := NewKeymap(&cfg.Keys)
	tv := NewTreeView(tree, cfg)
	tv.globalMode = true
	app := &App{
		treeView:         tv,
		statusBar:        NewStatusBar(cfg),
		tree:             tree,
		ptyManager:       mgr,
		queueStore:       queueBackendFor(mgr),
		notifyStore:      notificationBackendFor(mgr),
		statusStore:      sessionStatusBackendFor(mgr),
		launchers:        buildLaunchers(cfg),
		cfg:              cfg,
		keymap:           keymap,
		mode:             ModeNormal,
		treeVisible:      true,
		titleCh:          make(chan TermTitleMsg, 16),
		pendingName:      make(map[model.NodeID]*pendingNameState),
		queuedMessages:   make(map[model.NodeID]string),
		lastNotification: make(map[model.NodeID]time.Time),
		lastLocalInput:   make(map[model.NodeID]localInputEcho),
		globalMode:       true,
	}
	app.refreshQueuedMessages()
	app.syncQueueTree()
	app.refreshSessionStatuses()
	return app
}

// buildLaunchers creates a launcher for each supported tool.
func buildLaunchers(cfg *config.Config) map[string]tool.Launcher {
	return harness.NewLaunchers(cfg)
}

func queueBackendFor(mgr pty.SessionManager) queueBackend {
	if backend, ok := mgr.(queueBackend); ok {
		return backend
	}
	return nil
}

func notificationBackendFor(mgr pty.SessionManager) notificationBackend {
	if backend, ok := mgr.(notificationBackend); ok {
		return backend
	}
	return nil
}

func sessionStatusBackendFor(mgr pty.SessionManager) sessionStatusBackend {
	if backend, ok := mgr.(sessionStatusBackend); ok {
		return backend
	}
	return nil
}

// availableTools returns configured harness names. Launch failures are handled
// when a session starts; filtering here hides valid commands like npx wrappers
// and shell-managed commands.
func (a *App) availableTools() []string {
	if a.cfg == nil {
		return nil
	}
	toolSet := make(map[string]bool)
	if len(a.cfg.ExplicitHarnesses) > 0 {
		for name := range a.cfg.ExplicitHarnesses {
			if a.cfg.HasHarness(name) {
				toolSet[name] = true
			}
		}
		if d := a.cfg.General.DefaultHarness; d != "" && a.cfg.HasHarness(d) {
			toolSet[d] = true
		}
	} else {
		for name := range a.cfg.Harnesses {
			toolSet[name] = true
		}
	}
	tools := make([]string, 0, len(toolSet))
	for name := range toolSet {
		tools = append(tools, name)
	}
	sort.Strings(tools)
	if d := a.cfg.General.DefaultHarness; d != "" {
		for i, name := range tools {
			if name == d {
				copy(tools[1:i+1], tools[:i])
				tools[0] = name
				break
			}
		}
	}
	return tools
}

// launcherFor returns the launcher matching the node's tool type.
// Falls back to the Claude launcher if the tool name is unrecognized.
func (a *App) launcherFor(node *model.TreeNode) tool.Launcher {
	if l, ok := a.launchers[node.ToolOrDefault()]; ok {
		return l
	}
	return a.launchers[a.cfg.General.DefaultHarness]
}

func (a *App) providerForNode(node *model.TreeNode) string {
	return a.cfg.HarnessProvider(node.ToolOrDefault())
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	return tea.Batch(
		func() tea.Msg { return tea.RequestWindowSize() },
		a.tickCmd(),
		a.waitForTitle(),
	)
}

// waitForTitle returns a Cmd that waits for the next title change from a PTY.
func (a *App) waitForTitle() tea.Cmd {
	return func() tea.Msg {
		return <-a.titleCh
	}
}

func (a *App) tickCmd() tea.Cmd {
	return tea.Tick(time.Duration(a.cfg.General.TickRateMs)*time.Millisecond, func(t time.Time) tea.Msg {
		return centralTickMsg(t)
	})
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return a, a.handleResize(msg.Width, msg.Height)

	case centralTickMsg:
		return a, a.handleTick()

	case prefixTimeoutMsg:
		if a.mode == ModePrefix {
			a.mode = ModeNormal
		}
		return a, nil

	case sessionCreatedMsg:
		a.treeView.Refresh()
		a.markDirty()
		return a, nil

	case sessionExitedMsg:
		a.treeView.SetRunning(msg.NodeID, false)
		return a, nil

	case SessionExitedMsg:
		a.treeView.SetRunning(msg.NodeID, false)
		a.markNodeAttention(msg.NodeID, "exited", "session exited")
		return a, nil

	case SessionInvalidMsg:
		a.treeView.SetRunning(msg.NodeID, false)
		a.markNodeAttention(msg.NodeID, "invalid", "session invalid")
		a.tree.Remove(msg.NodeID)
		a.treeView.Refresh()
		a.markDirty()
		return a, nil

	case ConfigChangedMsg:
		if msg.Config != nil {
			a.applyConfig(msg.Config)
		}
		return a, nil

	case QueueChangedMsg:
		a.setQueuedMessages(msg.Messages)
		a.setQueueClaims(msg.Claims)
		if a.hasQueuedGroupMessage() {
			a.deliverQueuedMessages()
		}
		return a, nil

	case autoNameMsg:
		if node, ok := a.tree.Find(msg.NodeID); ok && !node.IsRoot && msg.Name != "" {
			a.tree.Rename(msg.NodeID, msg.Name)
			a.treeView.Refresh()
			a.markDirty()
		}
		return a, nil

	case dialogResultMsg:
		return a.handleDialogResult(msg)

	case commandPaletteResultMsg:
		return a.handleCommandPaletteResult(msg)

	case queueBoxResultMsg:
		return a.handleQueueBoxResult(msg)

	case TermTitleMsg:
		return a.handleTermTitle(msg)

	case SessionOutputMsg:
		a.handleSessionOutput(msg)
		return a, nil

	case SessionStatusMsg:
		a.treeView.SetHarnessStatus(msg.NodeID, msg.Status)
		return a, nil

	case tea.PasteMsg:
		if a.queueBoxActive() {
			a.queueBox.insertText(msg.String())
		} else if a.mode == ModeInsert && a.ptyManager.IsRunning(a.tree.Active) {
			// Forward pasted text to the active PTY.
			input := msg.String()
			a.recordLocalInput(a.tree.Active, input)
			a.ptyManager.WriteInput(a.tree.Active, input)
		} else if a.mode == ModeDialog && a.dialog != nil && a.dialog.Active() {
			a.dialog.InsertText(msg.String())
		}
		return a, nil

	case tea.MouseClickMsg:
		return a.handleMouseClick(msg)

	case tea.MouseMotionMsg:
		return a.handleMouseMotion(msg)

	case tea.MouseReleaseMsg:
		return a.handleMouseRelease(msg)

	case tea.MouseWheelMsg:
		switch msg.Mouse().Button {
		case tea.MouseWheelUp:
			a.scrollUp()
		case tea.MouseWheelDown:
			a.scrollDown()
		}
		return a, nil

	case tea.KeyPressMsg:
		if a.queueBoxActive() {
			cmd := a.queueBox.Update(msg)
			if !a.queueBox.Active() && cmd == nil {
				a.queueBox = nil
				a.resumeQueueDelivery()
			}
			return a, cmd
		}
		if a.palette.Active() {
			cmd := a.palette.Update(msg)
			if !a.palette.Active() {
				a.palette = nil
			}
			return a, cmd
		}
		// Help popup intercepts all keys when active.
		if a.helpPopup.Active() {
			cmd := a.helpPopup.Update(msg)
			if !a.helpPopup.Active() {
				a.helpPopup = nil
			}
			return a, cmd
		}
		return a.handleKeyPress(msg)
	}

	return a, nil
}

func (a *App) showHelp() (tea.Model, tea.Cmd) {
	w := a.cfg.Style.HelpWidth
	h := a.cfg.Style.HelpHeight
	// Clamp to terminal size
	if w > a.width-4 {
		w = a.width - 4
	}
	if h > a.height-2 {
		h = a.height - 2
	}
	a.helpPopup = NewHelpPopup(&a.cfg.Keys, w, h)
	return a, nil
}

func (a *App) showCommandPalette() (tea.Model, tea.Cmd) {
	w := a.cfg.Style.Dialog.SelectWidth
	if w <= 0 {
		w = 76
	}
	if a.width > 0 && w > a.width-4 {
		w = a.width - 4
	}
	if w < 42 {
		w = 42
	}
	a.palette = NewCommandPalette(&a.cfg.Keys, w, a.layout.ContentHeight)
	return a, nil
}

// defaultTitlePrefixes are initial titles Claude Code sends before the
// conversation has a real name. We skip these if the node already has
// a meaningful name (e.g., from a previous session or user rename).
var defaultTitlePrefixes = []string{"✳ Claude Code", "Claude Code"}

func (a *App) handleTermTitle(msg TermTitleMsg) (tea.Model, tea.Cmd) {
	if node, ok := a.tree.Find(msg.NodeID); ok && !node.IsRoot {
		// Title change means Claude Code is running — safe to mark as restorable.
		if !node.HasHistory {
			node.HasHistory = true
			a.markDirty()
		}
		// Don't overwrite a meaningful name with the generic initial title.
		if isDefaultTitle(msg.Title) && !isDefaultTitle(node.Name) && !isAutoGeneratedName(node.Name) {
			// Node already has a real name; skip the generic title.
		} else {
			a.tree.Rename(msg.NodeID, msg.Title)
			a.treeView.Refresh()
			a.markDirty()
		}
	}
	return a, a.waitForTitle()
}

func (a *App) handleSessionOutput(msg SessionOutputMsg) {
	node, ok := a.tree.Find(msg.NodeID)
	if !ok || !node.IsRunnable() {
		return
	}
	if msg.HarnessStatus != "" {
		a.treeView.SetHarnessStatus(msg.NodeID, msg.HarnessStatus)
	} else if msg.HarnessActivityKnown && !msg.HarnessActive {
		a.treeView.SetHarnessStatus(msg.NodeID, "idle")
	}
	if a.shouldMarkOutputActive(msg) {
		if msg.HarnessActivityKnown {
			a.treeView.SetHarnessStatus(msg.NodeID, "active")
		} else {
			a.treeView.MarkActive(msg.NodeID)
		}
	}

	inactive := a.tree.Active != msg.NodeID
	kind := msg.EventKind
	if kind == "" {
		kind = "output"
		if a.matchesAttentionPattern(msg.Text) {
			kind = "attention"
		}
	}
	eventText := msg.EventText
	if eventText == "" {
		eventText = eventSummary(msg.Text)
	}
	attention := kind == "attention"
	changed := false
	now := time.Now().Unix()

	if inactive && !node.Unread {
		node.Unread = true
		changed = true
	}
	if inactive && attention && !node.NeedsAttention {
		node.NeedsAttention = true
		changed = true
	}
	if inactive {
		node.LastEventAt = now
		node.LastEventKind = kind
		node.LastEventText = eventText
	}
	if changed {
		a.treeView.Refresh()
		a.markDirty()
	}
	if inactive && attention {
		a.notifyNode(node, "attention", "needs attention")
	} else if inactive && changed && node.Unread {
		a.notifyNode(node, "unread", "new output")
	}
}

type localInputEcho struct {
	text string
	at   time.Time
}

const localEchoSuppressWindow = 750 * time.Millisecond

func (a *App) recordLocalInput(nodeID model.NodeID, input string) {
	if nodeID == "" || input == "" {
		return
	}
	if strings.ContainsAny(input, "\r\n") {
		delete(a.lastLocalInput, nodeID)
		return
	}
	if a.lastLocalInput == nil {
		a.lastLocalInput = make(map[model.NodeID]localInputEcho)
	}
	a.lastLocalInput[nodeID] = localInputEcho{text: input, at: time.Now()}
}

func (a *App) shouldMarkOutputActive(msg SessionOutputMsg) bool {
	if msg.HarnessActivityKnown {
		return msg.HarnessActive
	}
	if a.tree.Active != msg.NodeID {
		return true
	}
	echo, ok := a.lastLocalInput[msg.NodeID]
	if !ok || time.Since(echo.at) > localEchoSuppressWindow {
		return true
	}
	if !strings.ContainsAny(msg.Text, "\r\n") {
		return false
	}
	return !looksLikeLocalEcho(msg.Text, echo.text)
}

func looksLikeLocalEcho(output, input string) bool {
	out := normalizeEchoText(output)
	in := normalizeEchoText(input)
	if out == "" || in == "" {
		return false
	}
	return out == in || strings.Contains(in, out) || strings.Contains(out, in)
}

func normalizeEchoText(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\x1b[?2004h", "")
	s = strings.ReplaceAll(s, "\x1b[?2004l", "")
	return strings.TrimSpace(s)
}

func (a *App) markNodeAttention(nodeID model.NodeID, kind, body string) {
	node, ok := a.tree.Find(nodeID)
	if !ok || !node.IsRunnable() {
		return
	}
	changed := false
	if !node.Unread {
		node.Unread = true
		changed = true
	}
	if !node.NeedsAttention {
		node.NeedsAttention = true
		changed = true
	}
	node.LastEventAt = time.Now().Unix()
	node.LastEventKind = kind
	node.LastEventText = eventSummary(body)
	if changed {
		a.treeView.Refresh()
		a.markDirty()
	}
	a.notifyNode(node, "attention", body)
}

func (a *App) clearNodeNotifications(nodeID model.NodeID) {
	node, ok := a.tree.Find(nodeID)
	if !ok || (!node.Unread && !node.NeedsAttention && node.LastEventKind == "") {
		return
	}
	node.Unread = false
	node.NeedsAttention = false
	node.LastEventKind = ""
	node.LastEventText = ""
	a.treeView.Refresh()
	a.markDirty()
}

func eventSummary(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", "\n"))
	if text == "" {
		return ""
	}
	line := strings.TrimSpace(strings.Split(text, "\n")[0])
	const maxRunes = 48
	runes := []rune(line)
	if len(runes) > maxRunes {
		line = string(runes[:maxRunes-1]) + "…"
	}
	return line
}

func (a *App) matchesAttentionPattern(text string) bool {
	lower := strings.ToLower(text)
	for _, pattern := range a.cfg.Notifications.AttentionPatterns {
		if pattern == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}

func (a *App) notifyNode(node *model.TreeNode, kind, body string) {
	if node == nil {
		return
	}
	title := "am: " + node.Name
	if a.notifyStore != nil {
		_ = a.notifyStore.Notify(node.ID, kind, title, body)
		return
	}
	if !a.cfg.Notifications.Enabled || !a.cfg.Notifications.Desktop {
		return
	}
	switch kind {
	case "attention":
		if !a.cfg.Notifications.OnAttention {
			return
		}
	case "unread":
		if !a.cfg.Notifications.OnUnread {
			return
		}
	}
	if !a.notificationReady(node.ID) {
		return
	}
	sendDesktopNotification(a.cfg.Notifications.Command, title, body)
}

func (a *App) notificationReady(nodeID model.NodeID) bool {
	cooldown := time.Duration(a.cfg.Notifications.CooldownSeconds) * time.Second
	if cooldown <= 0 {
		a.lastNotification[nodeID] = time.Now()
		return true
	}
	now := time.Now()
	if last, ok := a.lastNotification[nodeID]; ok && now.Sub(last) < cooldown {
		return false
	}
	a.lastNotification[nodeID] = now
	return true
}

func isDefaultTitle(title string) bool {
	for _, prefix := range defaultTitlePrefixes {
		if strings.HasPrefix(title, prefix) {
			return true
		}
	}
	return false
}

func isAutoGeneratedName(name string) bool {
	// Matches "session-N" or "name-fork" patterns from createSessionUnder/forkSession.
	return strings.HasPrefix(name, "session-") || strings.HasSuffix(name, "-fork")
}

func (a *App) handleKeyPress(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// With a selection, copy and scroll keys preserve it; anything else clears it.
	if a.selection != nil && a.mode == ModeNormal {
		if action, ok := a.keymap.MatchAction(msg.String()); ok {
			switch action {
			case config.ActionCopySelection:
				a.copySelection()
				return a, nil
			case config.ActionScrollUp, config.ActionScrollDown:
				return a.handleNormalKey(msg.String())
			}
		}
	}
	a.clearSelection()

	switch a.mode {
	case ModeDialog:
		if a.dialog != nil && a.dialog.Active() {
			cmd := a.dialog.Update(msg)
			return a, cmd
		}
		a.mode = a.prevMode
		return a, nil
	case ModeNormal:
		return a.handleNormalKey(msg.String())
	case ModePrefix:
		return a.handlePrefixKey(msg.String())
	case ModeInsert:
		return a.handleInsertKey(msg)
	}

	return a, nil
}

func (a *App) handleNormalKey(keystroke string) (tea.Model, tea.Cmd) {
	// Prefix key in normal mode enters insert mode (mirrors insert→normal toggle)
	if a.keymap.IsPrefix(keystroke) {
		return a.enterSession()
	}

	if action, ok := a.keymap.MatchAction(keystroke); ok {
		return a.executeAction(action)
	}

	// Session jump shortcuts (1-9, modifier+letter)
	if idx, ok := a.matchJumpShortcut(keystroke); ok {
		a.treeView.MoveTo(a.treeView.flatNodes[idx].Node.ID)
		a.autoAttach()
		return a, nil
	}

	if action, ok := a.keymap.MatchHoldPrefixAction(keystroke); ok {
		return a.executeAction(action)
	}

	// All actions are available in normal mode via their bound keys.
	return a, nil
}

func (a *App) handlePrefixKey(keystroke string) (tea.Model, tea.Cmd) {
	a.mode = ModeNormal
	action, ok := a.keymap.MatchAction(keystroke)
	if !ok {
		return a, nil
	}
	return a.executeAction(action)
}

// executeAction executes a resolved action.
// Shared by both normal and prefix modes.
func (a *App) executeAction(action config.Action) (tea.Model, tea.Cmd) {
	switch action {
	case config.ActionCursorUp:
		a.treeView.MoveUp()
		a.autoAttach()
	case config.ActionCursorDown:
		a.treeView.MoveDown()
		a.autoAttach()
	case config.ActionExpand:
		a.treeView.Expand()
	case config.ActionCollapse:
		a.treeView.Collapse()
	case config.ActionToggleNode:
		a.treeView.Toggle()
	case config.ActionEnterSession, config.ActionInsertMode:
		return a.enterSession()
	case config.ActionNewSession:
		return a.createSessionFromCursor()
	case config.ActionNewRootSession:
		return a.createSessionFromRoot()
	case config.ActionForkSession:
		return a.forkSession()
	case config.ActionDeleteSession:
		return a.deleteSession()
	case config.ActionRenameSession:
		return a.renameSession()
	case config.ActionNewGroup:
		return a.newGroup()
	case config.ActionMoveNode:
		return a.moveNode()
	case config.ActionTogglePin:
		return a.togglePin()
	case config.ActionNextSession:
		if id, ok := a.tree.NextSibling(a.treeView.CursorNodeID()); ok {
			a.treeView.MoveTo(id)
			a.autoAttach()
		}
	case config.ActionPrevSession:
		if id, ok := a.tree.PrevSibling(a.treeView.CursorNodeID()); ok {
			a.treeView.MoveTo(id)
			a.autoAttach()
		}
	case config.ActionNextAttention:
		a.jumpToNextAttention()
	case config.ActionMarkRead:
		a.markSelectionRead()
	case config.ActionRestoreSession:
		a.restoreSelection()
	case config.ActionRestoreAll:
		a.restoreAllSessions()
	case config.ActionStopSession:
		a.stopSelection()
	case config.ActionToggleTree:
		a.treeVisible = !a.treeVisible
		a.recalculateLayout()
		a.resizeRunningPTYs()
	case config.ActionHelp:
		return a.showHelp()
	case config.ActionQueueMessage:
		return a.queueMessage()
	case config.ActionWorktreeSession:
		return a.worktreeSession()
	case config.ActionWorktreeRootSession:
		return a.worktreeRootSession()
	case config.ActionOpenProject:
		return a.openProject()
	case config.ActionCommandPalette:
		return a.showCommandPalette()
	case config.ActionScrollUp:
		a.scrollUp()
	case config.ActionScrollDown:
		a.scrollDown()
	case config.ActionQuit:
		return a.quit()
	}

	return a, nil
}

func (a *App) handleInsertKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	keystroke := msg.String()

	// Prefix key escapes back to normal mode
	if a.keymap.IsPrefix(keystroke) {
		a.mode = ModeNormal
		return a, nil
	}

	if action, ok := a.keymap.MatchHoldPrefixAction(keystroke); ok {
		a.mode = ModeNormal
		return a.executeAction(action)
	}

	// Write input directly to the PTY.
	activeID := a.tree.Active
	if a.ptyManager.IsRunning(activeID) {
		input := keyToInput(msg)
		if input != "" {
			a.recordLocalInput(activeID, input)
			a.ptyManager.WriteInput(activeID, input)
			a.scrollOffset = 0 // snap to bottom on input
		}

		// Capture first message as session name.
		if pn, ok := a.pendingName[activeID]; ok {
			a.captureFirstMessage(activeID, pn, msg)
		}

		return a, nil
	}

	return a, nil
}

const maxPendingNameLen = 80

type pendingNameState struct {
	buf       strings.Builder
	isFork    bool
	harnessID string
}

// captureFirstMessage accumulates keystrokes until Enter, then renames the node.
// For harnesses with auto-name enabled, it runs auto_name_cmd to refine
// the name. For new sessions, Claude Code's OSC title handles naming automatically.
func (a *App) captureFirstMessage(nodeID model.NodeID, pn *pendingNameState, msg tea.KeyPressMsg) {
	key := msg.String()

	switch key {
	case "enter":
		rawName := strings.TrimSpace(pn.buf.String())
		delete(a.pendingName, nodeID)
		if rawName == "" {
			return
		}

		// Set the raw text as an immediate name.
		a.tree.Rename(nodeID, rawName)
		a.treeView.Refresh()
		a.markDirty()

		// Run auto-name command if configured for this session type.
		if h, ok := a.autoNameHarness(pn.harnessID, pn.isFork); ok {
			a.runAutoName(nodeID, rawName, h)
		}
	case "backspace":
		runes := []rune(pn.buf.String())
		if len(runes) > 0 {
			pn.buf.Reset()
			pn.buf.WriteString(string(runes[:len(runes)-1]))
		}
	case "escape", "esc":
		delete(a.pendingName, nodeID)
	default:
		ch := key
		if key == "space" {
			ch = " "
		}
		if len([]rune(ch)) == 1 && pn.buf.Len() < maxPendingNameLen {
			pn.buf.WriteString(ch)
		}
	}
}

// autoNameHarness returns the harness config if its auto-name command should run.
func (a *App) autoNameHarness(harnessID string, isFork bool) (config.HarnessConfig, bool) {
	if a.cfg == nil {
		return config.HarnessConfig{}, false
	}
	h, ok := a.cfg.Harness(harnessID)
	if !ok || h.AutoNameCmd == "" {
		return config.HarnessConfig{}, false
	}
	switch h.AutoNameFor {
	case "all":
		return h, true
	case "none":
		return config.HarnessConfig{}, false
	case "fork":
		return h, isFork
	default:
		return h, isFork
	}
}

// runAutoName executes the auto_name_cmd in the background, piping the raw
// message via stdin, and sends an autoNameMsg with the result.
func (a *App) runAutoName(nodeID model.NodeID, rawMessage string, h config.HarnessConfig) {
	go func() {
		cmd := exec.Command("sh", "-c", h.AutoNameCmd)
		cmd.Stdin = bytes.NewReader([]byte(rawMessage))
		cmd.Env = tool.MergeEnv(os.Environ(), h.Env)
		out, err := cmd.Output()
		if err != nil {
			return
		}
		name := strings.TrimSpace(string(out))
		if name == "" {
			return
		}
		// Truncate long names (rune-safe to avoid splitting multi-byte UTF-8)
		if runes := []rune(name); len(runes) > maxPendingNameLen {
			name = string(runes[:maxPendingNameLen])
		}
		a.titleCh <- TermTitleMsg{NodeID: nodeID, Title: name}
	}()
}

func (a *App) handleResize(width, height int) tea.Cmd {
	a.width = width
	a.height = height
	a.recalculateLayout()
	a.resizeRunningPTYs()
	return nil
}

func (a *App) resizeRunningPTYs() {
	if a.ptyManager == nil {
		return
	}
	for _, id := range a.ptyManager.RunningIDs() {
		a.ptyManager.ResizePTY(id, a.layout.TermPaneWidth, a.layout.ContentHeight)
	}
}

func (a *App) recalculateLayout() {
	treePaneWidth := 0
	if a.treeVisible {
		treePaneWidth = a.cfg.General.TreePaneWidth
	}
	a.layout = CalculateLayout(a.width, a.height, treePaneWidth)
	a.treeView.SetSize(a.layout.TreePaneWidth, a.layout.ContentHeight)
	a.statusBar.SetWidth(a.layout.TotalWidth)
}

func (a *App) handleTick() tea.Cmd {
	a.treeView.AdvanceProgress()
	a.adjustScrollForNewContent()
	a.syncSessionIDs()
	a.syncQueueTree()
	if a.dirty && a.store != nil {
		a.store.Save(a.tree)
		a.dirty = false
	}

	// Direct/local managers do not have a daemon to own queue delivery. For
	// group-owned queues, also keep an app-side fallback so newly edited group
	// topology can route prompts before the daemon has caught up.
	if a.queueStore == nil || a.hasQueuedGroupMessage() {
		a.deliverQueuedMessages()
	}

	return a.tickCmd()
}

func (a *App) queueMessage() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return a, nil
	}

	w := a.cfg.Style.Dialog.SelectWidth
	if w <= 0 {
		w = 84
	}
	if a.width > 0 && w > a.width-4 {
		w = a.width - 4
	}
	a.refreshQueuedMessages()
	a.syncQueueTree()
	a.pauseQueueDelivery()
	a.queueBox = NewQueueBox(cursorNode.ID, cursorNode.Name, a.queueEntries(), w, a.layout.ContentHeight)

	return a, nil
}

func (a *App) queueEntries() []queueBoxEntry {
	entries := make([]queueBoxEntry, 0, len(a.queuedMessages)+len(a.queueClaims))
	for nodeID, msg := range a.queuedMessages {
		if msg == "" {
			continue
		}
		name := string(nodeID)
		if node, ok := a.tree.Find(nodeID); ok {
			name = node.Name
		}
		entries = append(entries, queueBoxEntry{NodeID: nodeID, Name: name, Message: msg})
	}
	for _, claim := range a.queueClaims {
		if claim.Message == "" || claim.TargetID == "" {
			continue
		}
		name := string(claim.NodeID)
		if node, ok := a.tree.Find(claim.NodeID); ok {
			name = node.Name
		}
		claimedBy := string(claim.TargetID)
		if node, ok := a.tree.Find(claim.TargetID); ok {
			claimedBy = node.Name
		}
		entries = append(entries, queueBoxEntry{
			NodeID:      claim.NodeID,
			Name:        name,
			Message:     claim.Message,
			ClaimedByID: claim.TargetID,
			ClaimedBy:   claimedBy,
			ClaimedAt:   claim.ClaimedAt,
		})
	}
	return entries
}

func (a *App) refreshQueuedMessages() {
	if a.queueStore == nil {
		return
	}
	messages, err := a.queueStore.QueuedMessages()
	if err != nil {
		return
	}
	a.setQueuedMessages(messages)
}

func (a *App) syncQueueTree() {
	if a.queueStore == nil {
		return
	}
	_ = a.queueStore.SetQueueTree(a.tree)
}

func (a *App) refreshSessionStatuses() {
	if a.statusStore == nil {
		return
	}
	statuses, err := a.statusStore.SessionStatuses()
	if err != nil {
		return
	}
	for nodeID, status := range statuses {
		a.treeView.SetHarnessStatus(nodeID, status)
	}
}

func (a *App) setQueuedMessages(messages map[model.NodeID]string) {
	for nodeID := range a.queuedMessages {
		a.treeView.SetQueued(nodeID, false)
	}
	a.queuedMessages = make(map[model.NodeID]string, len(messages))
	for nodeID, msg := range messages {
		if strings.TrimSpace(msg) == "" {
			continue
		}
		a.setQueuedMessageLocal(nodeID, msg)
	}
	if a.queueBoxActive() {
		a.queueBox.UpdateEntries(a.queueEntries())
	}
}

func (a *App) setQueueClaims(claims []QueueClaimMsg) {
	if claims == nil {
		claims = nil
	}
	a.queueClaims = append([]QueueClaimMsg(nil), claims...)
	if a.queueBoxActive() {
		a.queueBox.UpdateEntries(a.queueEntries())
	}
}

func (a *App) setQueuedMessageLocal(nodeID model.NodeID, message string) {
	message = strings.TrimSpace(message)
	if message == "" {
		delete(a.queuedMessages, nodeID)
		a.treeView.SetQueued(nodeID, false)
		return
	}
	a.queuedMessages[nodeID] = message
	a.treeView.SetQueued(nodeID, true)
}

func (a *App) pauseQueueDelivery() {
	if a.queueStore == nil {
		return
	}
	_ = a.queueStore.SetQueuePaused(true)
}

func (a *App) resumeQueueDelivery() {
	if a.queueStore == nil {
		return
	}
	_ = a.queueStore.SetQueuePaused(false)
}

func (a *App) handleQueueBoxResult(msg queueBoxResultMsg) (tea.Model, tea.Cmd) {
	a.queueBox = nil
	defer a.resumeQueueDelivery()
	trimmed := strings.TrimSpace(msg.Message)
	if msg.Kind != queueBoxResultSave || msg.NodeID == "" || trimmed == "" {
		if msg.Kind == queueBoxResultJump && msg.NodeID != "" {
			a.treeView.RevealAndMoveTo(msg.NodeID)
			a.tree.SetActive(msg.NodeID)
			a.clearNodeNotifications(msg.NodeID)
			a.scrollOffset = 0
			a.autoAttach()
		}
		return a, nil
	}
	if a.queueStore != nil {
		a.syncQueueTree()
		var err error
		if backend, ok := a.queueStore.(queueTreeMessageBackend); ok {
			err = backend.SetQueuedMessageWithTree(msg.NodeID, trimmed, a.tree)
		} else {
			err = a.queueStore.SetQueuedMessage(msg.NodeID, trimmed)
		}
		if err == nil {
			a.setQueuedMessageLocal(msg.NodeID, trimmed)
		}
		return a, nil
	}
	a.setQueuedMessageLocal(msg.NodeID, trimmed)
	return a, nil
}

func (a *App) handleCommandPaletteResult(msg commandPaletteResultMsg) (tea.Model, tea.Cmd) {
	if !msg.Confirmed || msg.Action == "" {
		return a, nil
	}
	if msg.Action == config.ActionCommandPalette {
		return a.showCommandPalette()
	}
	return a.executeAction(msg.Action)
}

func (a *App) jumpToNextAttention() {
	target, ok := a.nextAttentionNode(a.treeView.CursorNodeID())
	if !ok {
		return
	}
	a.treeView.RevealAndMoveTo(target)
	a.autoAttach()
}

func (a *App) nextAttentionNode(after model.NodeID) (model.NodeID, bool) {
	nodes := a.tree.FlattenVisible(nil)
	if len(nodes) == 0 {
		return "", false
	}
	start := -1
	for i, fn := range nodes {
		if fn.Node.ID == after {
			start = i
			break
		}
	}
	for step := 1; step <= len(nodes); step++ {
		idx := (start + step + len(nodes)) % len(nodes)
		node := nodes[idx].Node
		if node.IsRunnable() && node.NeedsAttention {
			return node.ID, true
		}
	}
	return "", false
}

func (a *App) markSelectionRead() {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return
	}
	if cursorNode.IsGroup {
		for _, id := range a.tree.Descendants(cursorNode.ID) {
			a.clearNodeNotifications(id)
		}
	} else {
		a.clearNodeNotifications(cursorNode.ID)
	}
	a.treeView.Refresh()
	a.treeView.MoveTo(cursorNode.ID)
}

func (a *App) restoreSelection() {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil {
		return
	}
	if cursorNode.IsRoot {
		a.restoreAllSessions()
		return
	}
	if cursorNode.IsGroup {
		a.restoreSessions(a.runnableDescendants(cursorNode.ID), false)
		a.treeView.MoveTo(cursorNode.ID)
		return
	}
	if cursorNode.IsRunnable() {
		a.restoreSessions([]*model.TreeNode{cursorNode}, true)
	}
}

func (a *App) restoreAllSessions() {
	a.restoreSessions(a.tree.SessionNodes(), false)
}

func (a *App) restoreSessions(nodes []*model.TreeNode, attachSingle bool) {
	restored := 0
	for _, node := range nodes {
		if node == nil || !node.IsRunnable() || !node.HasHistory || a.ptyManager.IsRunning(node.ID) {
			continue
		}
		previousMode := a.mode
		a.launchSession(node, nil, false)
		if !a.ptyManager.IsRunning(node.ID) {
			a.mode = previousMode
			continue
		}
		if attachSingle && len(nodes) == 1 {
			a.tree.SetActive(node.ID)
			a.clearNodeNotifications(node.ID)
			a.scrollOffset = 0
			a.mode = ModeInsert
		} else {
			a.mode = previousMode
		}
		restored++
	}
	if restored > 0 {
		a.treeView.Refresh()
	}
}

func (a *App) stopSelection() {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil {
		return
	}
	if cursorNode.IsRoot {
		a.stopSessions(a.tree.SessionNodes())
		return
	}
	if cursorNode.IsGroup {
		a.stopSessions(a.runnableDescendants(cursorNode.ID))
		a.treeView.MoveTo(cursorNode.ID)
		return
	}
	if cursorNode.IsRunnable() {
		a.stopSessions([]*model.TreeNode{cursorNode})
	}
}

func (a *App) stopSessions(nodes []*model.TreeNode) {
	stopped := false
	for _, node := range nodes {
		if node == nil || !node.IsRunnable() || !a.ptyManager.IsRunning(node.ID) {
			continue
		}
		a.ptyManager.Close(node.ID)
		a.treeView.SetRunning(node.ID, false)
		node.ManualStopped = true
		stopped = true
	}
	if stopped {
		if activeNode := a.activeNode(); activeNode == nil || !a.ptyManager.IsRunning(activeNode.ID) {
			a.mode = ModeNormal
		}
		a.treeView.Refresh()
		a.markDirty()
	}
}

func (a *App) activeNode() *model.TreeNode {
	node, ok := a.tree.Find(a.tree.Active)
	if !ok {
		return nil
	}
	return node
}

func (a *App) runnableDescendants(parentID model.NodeID) []*model.TreeNode {
	ids := a.tree.Descendants(parentID)
	nodes := make([]*model.TreeNode, 0, len(ids))
	for _, id := range ids {
		node, ok := a.tree.Find(id)
		if ok && node.IsRunnable() {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

func (a *App) commandPaletteActive() bool {
	return a.palette != nil && a.palette.Active()
}

func (a *App) helpPopupActive() bool {
	return a.helpPopup != nil && a.helpPopup.Active()
}

func (a *App) queueBoxActive() bool {
	return a.queueBox != nil && a.queueBox.Active()
}

func (a *App) hasQueuedGroupMessage() bool {
	for nodeID := range a.queuedMessages {
		if node, ok := a.tree.Find(nodeID); ok && node.IsGroup {
			return true
		}
	}
	return false
}

// deliverQueuedMessages checks sessions with queued messages and sends
// them when the terminal shows the ready prompt.
func (a *App) deliverQueuedMessages() {
	if a.queueBoxActive() {
		return
	}
	if len(a.queuedMessages) == 0 {
		return
	}
	pattern := a.cfg.General.QueuePromptPattern
	if pattern == "" {
		return
	}

	for nodeID, msg := range a.queuedMessages {
		targets := a.tree.QueueTargets(nodeID)
		delivered := false
		for _, targetID := range targets {
			content, ok := a.ptyManager.GetCachedContent(targetID)
			if !ok || content == "" {
				continue
			}
			if strings.Contains(content, pattern) {
				a.deliverQueuedMessageToTarget(nodeID, targetID, msg)
				delivered = true
				break
			}
		}
		if delivered || (len(targets) == 1 && targets[0] == nodeID) {
			continue
		}
		for _, targetID := range targets {
			if a.treeView.statusNodes[targetID] == "active" {
				continue
			}
			a.deliverQueuedMessageToTarget(nodeID, targetID, msg)
			break
		}
	}
}

func (a *App) deliverQueuedMessageToTarget(nodeID, targetID model.NodeID, message string) {
	a.recordLocalInput(targetID, message+"\r")
	a.ptyManager.WriteInput(targetID, message+"\r")
	delete(a.queuedMessages, nodeID)
	a.treeView.SetQueued(nodeID, false)
	if a.queueStore != nil {
		_ = a.queueStore.SetQueuedMessage(nodeID, "")
	}
	a.recordQueueClaim(nodeID, targetID, message)
}

func (a *App) recordQueueClaim(nodeID, targetID model.NodeID, message string) {
	a.queueClaims = append(a.queueClaims, QueueClaimMsg{
		NodeID:    nodeID,
		TargetID:  targetID,
		Message:   message,
		ClaimedAt: time.Now().Unix(),
	})
	if len(a.queueClaims) > 100 {
		a.queueClaims = a.queueClaims[len(a.queueClaims)-100:]
	}
	if a.queueBoxActive() {
		a.queueBox.UpdateEntries(a.queueEntries())
	}
}

func (a *App) createSessionFromCursor() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil {
		return a.createSessionUnder(a.projectRoot())
	}
	// Create under the enclosing worktree group, or project root if not in a worktree.
	if group := a.tree.FindEnclosingGroup(cursorNode.ID); group != nil {
		return a.createSessionUnder(group.ID)
	}
	return a.createSessionUnder(a.projectRoot())
}

func (a *App) createSessionFromRoot() (tea.Model, tea.Cmd) {
	// In global mode, Shift+C always shows the tmux dir picker so the user
	// can choose which project to create a new session in.
	if a.globalMode {
		return a.showTmuxDirPicker()
	}
	return a.createSessionUnder(a.projectRoot())
}

// projectRoot returns the effective root for session creation. In normal mode
// this is simply the tree root. In global mode it walks up from the cursor to
// find the top-level project group (a direct child of the global root with
// IsGroup=true). Returns the global root as a fallback when no project group
// is found (e.g., cursor is nil or on the root itself) — callers must guard
// against this case in global mode.
func (a *App) projectRoot() model.NodeID {
	if !a.globalMode {
		return a.tree.Root
	}
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil {
		return a.tree.Root
	}
	// Walk up to find the top-level project group (direct child of root).
	node := cursorNode
	for {
		if node.IsRoot {
			return a.tree.Root
		}
		parent, ok := a.tree.Find(node.ParentID)
		if !ok {
			return a.tree.Root
		}
		if parent.IsRoot {
			// node is a direct child of root — the project group.
			if node.IsGroup {
				return node.ID
			}
			return a.tree.Root
		}
		node = parent
	}
}

// showTmuxDirPicker opens a dialog listing tmux pane directories (excluding
// those that already have project groups in the tree) for the user to pick
// where to create a new session.
func (a *App) showTmuxDirPicker() (tea.Model, tea.Cmd) {
	panes := TmuxProjectDirs()
	if len(panes) == 0 {
		return a, nil
	}

	// Exclude dirs already in the tree as project groups.
	existing := make(map[string]bool)
	for _, child := range a.tree.Children(a.tree.Root) {
		existing[child.WorkDir] = true
	}
	home, _ := os.UserHomeDir()
	var options []string
	a.tmuxPickerDirs = nil
	for _, pane := range panes {
		if !existing[pane.WorkDir] {
			displayDir := pane.WorkDir
			if home != "" {
				displayDir = strings.Replace(displayDir, home, "~", 1)
			}
			options = append(options, pane.Session+" ("+displayDir+")")
			a.tmuxPickerDirs = append(a.tmuxPickerDirs, pane.WorkDir)
		}
	}
	if len(options) == 0 {
		return a, nil
	}

	a.pendingTmuxPick = true
	a.dialog = NewSelectDialog("New session in", options)
	a.initDialog(a.dialog)
	a.prevMode = a.mode
	a.mode = ModeDialog

	return a, nil
}

// handleTmuxDirPick creates a new project group for the selected tmux directory
// and creates a session under it. selectedIdx is the index into tmuxPickerDirs.
func (a *App) handleTmuxDirPick(selectedIdx int) (tea.Model, tea.Cmd) {
	if selectedIdx < 0 || selectedIdx >= len(a.tmuxPickerDirs) {
		return a, nil
	}
	workDir := a.tmuxPickerDirs[selectedIdx]
	a.tmuxPickerDirs = nil

	// Create a project group for this directory.
	groupName := filepath.Base(workDir)
	group, err := a.tree.AddGroup(a.tree.Root, groupName, workDir)
	if err != nil {
		return a, nil
	}

	// Create a session under the new group.
	return a.createSessionUnder(group.ID)
}

func (a *App) createSessionUnder(parentID model.NodeID) (tea.Model, tea.Cmd) {
	// In global mode with no project context, show tmux dir picker.
	if a.globalMode && parentID == a.tree.Root {
		return a.showTmuxDirPicker()
	}

	// If multiple tools are available, ask which one to use.
	tools := a.availableTools()
	if len(tools) > 1 {
		a.pendingToolPick = &pendingToolPickState{parentID: parentID}
		a.dialog = NewSelectDialog("Tool", tools)
		a.initDialog(a.dialog)
		a.prevMode = a.mode
		a.mode = ModeDialog
		return a, nil
	}

	// Single tool — create immediately.
	toolName := a.cfg.General.DefaultHarness
	if len(tools) == 1 {
		toolName = tools[0]
	}
	return a.createSessionWithTool(parentID, nil, false, toolName)
}

func (a *App) createSessionWithTool(parentID model.NodeID, parentNode *model.TreeNode, isFork bool, toolName string) (tea.Model, tea.Cmd) {
	if !a.cfg.HasHarness(toolName) {
		return a, nil
	}

	sessionID := uuid.New().String()
	children := a.tree.Children(parentID)
	parent, _ := a.tree.Find(parentID)
	projRootID := a.projectRoot()
	projRoot := a.tree.Nodes[projRootID]
	workDir := projRoot.WorkDir
	if parent != nil && parent.WorkDir != "" {
		workDir = parent.WorkDir
	}

	baseName := "session"
	if parent != nil && !parent.IsRoot {
		baseName = parent.Name
	}
	name := fmt.Sprintf("%s-%d", baseName, len(children)+1)

	node, err := a.tree.AddChild(parentID, name, sessionID, workDir)
	if err != nil {
		return a, nil
	}
	node.Tool = toolName

	if a.globalMode {
		prefix := daemon.HashForWorkDir(projRoot.WorkDir)[:6]
		a.reprefixNode(node, prefix)
	}

	a.tree.SetActive(node.ID)
	a.treeView.Refresh()
	a.treeView.MoveTo(node.ID)
	a.pendingName[node.ID] = &pendingNameState{isFork: isFork, harnessID: node.ToolOrDefault()}
	a.markDirty()

	return a, a.launchSession(node, parentNode, !isFork || parentNode == nil)
}

// reprefixNode changes a leaf node's ID to include the given prefix, updating
// all tree references. Used in global mode to ensure new nodes route correctly
// through the MultiplexSessionManager. Only safe for leaf nodes (no children).
func (a *App) reprefixNode(node *model.TreeNode, prefix string) {
	if len(node.ChildrenIDs) > 0 {
		return // only safe for leaf nodes
	}

	oldID := node.ID
	newID := model.NodeID(prefix + "_" + string(oldID))

	// Update the node itself.
	delete(a.tree.Nodes, oldID)
	node.ID = newID
	a.tree.Nodes[newID] = node

	// Update parent's children list.
	if parent, ok := a.tree.Nodes[node.ParentID]; ok {
		for i, childID := range parent.ChildrenIDs {
			if childID == oldID {
				parent.ChildrenIDs[i] = newID
				break
			}
		}
	}
}

type pendingWorktreeCleanState struct {
	workDir string // worktree directory to remove
	branch  string // branch name (for unmerged confirmation)
}

type pendingWorktreeState struct {
	parentID      model.NodeID
	currentBranch string
	workDir       string
}

type pendingToolPickState struct {
	parentID   model.NodeID
	parentNode *model.TreeNode // non-nil for fork
	isFork     bool
}

func (a *App) worktreeSession() (tea.Model, tea.Cmd) {
	projRootID := a.projectRoot()
	if a.globalMode && projRootID == a.tree.Root {
		return a, nil
	}
	rootWorkDir := a.tree.Nodes[projRootID].WorkDir
	parentID := projRootID
	workDir := rootWorkDir

	// If cursor is inside a worktree group, branch from that worktree.
	cursorNode := a.treeView.CursorNode()
	if cursorNode != nil {
		if group := a.tree.FindEnclosingGroup(cursorNode.ID); group != nil {
			parentID = group.ID
			workDir = group.WorkDir
		}
	}

	currentBranch := gitCurrentBranch(workDir)

	a.pendingWorktree = &pendingWorktreeState{
		parentID:      parentID,
		currentBranch: currentBranch,
		workDir:       workDir,
	}
	branches := gitWorktreeBranches(gitRepoRoot(workDir))
	a.dialog = NewInputSelectDialog("Worktree branch", currentBranch, branches)
	a.initDialog(a.dialog)
	a.prevMode = a.mode
	a.mode = ModeDialog

	return a, nil
}

func (a *App) worktreeRootSession() (tea.Model, tea.Cmd) {
	projRootID := a.projectRoot()
	if a.globalMode && projRootID == a.tree.Root {
		return a, nil
	}
	workDir := a.tree.Nodes[projRootID].WorkDir
	defaultBranch := gitDefaultBranch(workDir)

	a.pendingWorktree = &pendingWorktreeState{
		parentID:      projRootID,
		currentBranch: defaultBranch,
		workDir:       workDir,
	}
	branches := gitWorktreeBranches(gitRepoRoot(workDir))
	a.dialog = NewInputSelectDialog("Worktree branch", "", branches)
	a.initDialog(a.dialog)
	a.prevMode = a.mode
	a.mode = ModeDialog

	return a, nil
}

func (a *App) handleWorktreeResult(branch string) (tea.Model, tea.Cmd) {
	pw := a.pendingWorktree
	a.pendingWorktree = nil

	if pw == nil || branch == "" {
		return a, nil
	}
	if err := validateBranchName(branch); err != nil {
		return a, nil
	}

	workDir := pw.workDir
	parentID := pw.parentID

	// If branch differs from current, set up a worktree and create a group node.
	if branch != pw.currentBranch {
		wtPath := worktreeDir(pw.workDir, a.cfg.General.WorktreeDir, branch)
		if !gitWorktreeExists(wtPath) {
			if err := gitWorktreeAdd(pw.workDir, wtPath, branch); err != nil {
				// The branch may already be checked out as a worktree at a
				// different path (e.g. created externally). Use that path.
				if existing := gitWorktreePathForBranch(pw.workDir, branch); existing != "" {
					wtPath = existing
				} else {
					return a, nil
				}
			}
		}
		workDir = wtPath

		// Reuse existing group if one already exists for this worktree path.
		var group *model.TreeNode
		for _, child := range a.tree.Children(pw.parentID) {
			if child.IsGroup && child.WorkDir == workDir {
				group = child
				break
			}
		}
		if group == nil {
			var err error
			group, err = a.tree.AddGroup(pw.parentID, branch, workDir)
			if err != nil {
				return a, nil
			}
		}
		parentID = group.ID

		// Watch the worktree's Claude project dir for session ID changes.
		if a.sessionWatcher != nil {
			a.sessionWatcher.AddDir(workDir)
		}
	}

	// Create a session under the group (or parent if same branch).
	return a.createSessionUnder(parentID)
}

func (a *App) forkSession() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot || cursorNode.SessionID == "" {
		return a, nil
	}
	// In global mode, forking requires a project context.
	if a.globalMode && a.projectRoot() == a.tree.Root {
		return a, nil
	}

	sessionID := uuid.New().String()
	name := cursorNode.Name + "-fork"

	node, err := a.tree.AddChild(cursorNode.ID, name, sessionID, cursorNode.WorkDir)
	if err != nil {
		return a, nil
	}
	// Inherit the parent's tool so forks use the same coding assistant.
	node.Tool = cursorNode.ToolOrDefault()

	if a.globalMode {
		projRoot := a.tree.Nodes[a.projectRoot()]
		prefix := daemon.HashForWorkDir(projRoot.WorkDir)[:6]
		a.reprefixNode(node, prefix)
	}

	a.tree.SetActive(node.ID)
	a.treeView.Refresh()
	a.treeView.MoveTo(node.ID)
	a.pendingName[node.ID] = &pendingNameState{isFork: true, harnessID: node.ToolOrDefault()}
	a.markDirty()

	// Only fork if parent has conversation history; otherwise just create fresh
	var parentForFork *model.TreeNode
	if cursorNode.HasHistory {
		parentForFork = cursorNode
	}
	return a, a.launchSession(node, parentForFork, true)
}

func (a *App) deleteSession() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return a, nil
	}
	a.pendingDelete = cursorNode.ID
	children := a.tree.Descendants(cursorNode.ID)
	msg := fmt.Sprintf("Delete %q?", cursorNode.Name)
	if len(children) > 0 {
		msg = fmt.Sprintf("Delete %q and %d children?", cursorNode.Name, len(children))
	}
	a.dialog = NewConfirmDialog("Delete", msg)
	a.initDialog(a.dialog)
	a.prevMode = a.mode
	a.mode = ModeDialog

	return a, nil
}

func (a *App) renameSession() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return a, nil
	}

	a.dialog = NewInputDialog("Rename session", "")
	a.initDialog(a.dialog)
	a.prevMode = a.mode
	a.mode = ModeDialog

	return a, nil
}

func (a *App) newGroup() (tea.Model, tea.Cmd) {
	parentID := a.groupParentForCursor()
	if parentID == "" {
		return a, nil
	}
	a.pendingGroupParent = parentID
	a.dialog = NewInputDialog("New group", "")
	a.initDialog(a.dialog)
	a.prevMode = a.mode
	a.mode = ModeDialog
	return a, nil
}

func (a *App) groupParentForCursor() model.NodeID {
	projRootID := a.projectRoot()
	if a.globalMode && projRootID == a.tree.Root {
		return ""
	}
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return projRootID
	}
	if cursorNode.IsGroup {
		return cursorNode.ID
	}
	if group := a.tree.FindEnclosingGroup(cursorNode.ID); group != nil {
		return group.ID
	}
	return projRootID
}

func (a *App) moveNode() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return a, nil
	}
	candidates, labels := a.moveDestinations(cursorNode)
	if len(candidates) == 0 {
		return a, nil
	}
	a.pendingMoveNode = cursorNode.ID
	a.pendingMoveCandidates = candidates
	a.dialog = NewSelectDialog("Move to", labels)
	a.initDialog(a.dialog)
	a.prevMode = a.mode
	a.mode = ModeDialog
	return a, nil
}

func (a *App) moveDestinations(node *model.TreeNode) ([]model.NodeID, []string) {
	var candidates []model.NodeID
	var labels []string
	projRootID := a.projectRoot()
	if a.globalMode && projRootID == a.tree.Root {
		return nil, nil
	}
	addCandidate := func(dest *model.TreeNode, label string) {
		if dest == nil || dest.ID == node.ID || dest.ID == node.ParentID {
			return
		}
		for _, descID := range a.tree.Descendants(node.ID) {
			if descID == dest.ID {
				return
			}
		}
		candidates = append(candidates, dest.ID)
		labels = append(labels, label)
	}
	if root, ok := a.tree.Find(projRootID); ok {
		addCandidate(root, root.Name+" (project root)")
	}
	a.tree.Walk(func(candidate *model.TreeNode, depth int) bool {
		if candidate.IsGroup {
			if a.globalMode && !a.nodeBelongsToProject(candidate, projRootID) {
				return true
			}
			addCandidate(candidate, candidate.Name)
		}
		return true
	})
	return candidates, labels
}

func (a *App) nodeBelongsToProject(node *model.TreeNode, projectID model.NodeID) bool {
	for node != nil && !node.IsRoot {
		if node.ID == projectID {
			return true
		}
		parent, ok := a.tree.Find(node.ParentID)
		if !ok {
			return false
		}
		node = parent
	}
	return projectID == a.tree.Root
}

func (a *App) togglePin() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return a, nil
	}
	if err := a.tree.SetPinned(cursorNode.ID, !cursorNode.Pinned); err != nil {
		return a, nil
	}
	a.treeView.Refresh()
	a.treeView.MoveTo(cursorNode.ID)
	a.markDirty()
	return a, nil
}

func (a *App) handleMoveResult(selectedIdx int) (tea.Model, tea.Cmd) {
	nodeID := a.pendingMoveNode
	candidates := a.pendingMoveCandidates
	a.pendingMoveNode = ""
	a.pendingMoveCandidates = nil
	if nodeID == "" || selectedIdx < 0 || selectedIdx >= len(candidates) {
		return a, nil
	}
	if err := a.tree.MoveNode(nodeID, candidates[selectedIdx]); err != nil {
		return a, nil
	}
	a.treeView.Refresh()
	a.treeView.MoveTo(nodeID)
	a.autoAttach()
	a.markDirty()
	return a, nil
}

func (a *App) handleDialogResult(msg dialogResultMsg) (tea.Model, tea.Cmd) {
	if a.prevMode != ModeDialog {
		a.mode = a.prevMode
	} else {
		a.mode = ModeNormal
	}
	a.dialog = nil

	if !msg.Confirmed {
		a.pendingWorktree = nil
		a.pendingWorktreeClean = nil
		a.pendingTmuxPick = false
		a.pendingToolPick = nil
		a.pendingGroupParent = ""
		a.pendingMoveNode = ""
		a.pendingMoveCandidates = nil
		return a, nil
	}

	// Tool picker result — create session with the selected tool.
	if a.pendingToolPick != nil {
		pt := a.pendingToolPick
		a.pendingToolPick = nil
		return a.createSessionWithTool(pt.parentID, pt.parentNode, pt.isFork, msg.Input)
	}

	// Tmux dir picker result — create a project group and session.
	if a.pendingTmuxPick {
		a.pendingTmuxPick = false
		return a.handleTmuxDirPick(msg.SelectedIdx)
	}

	if a.pendingMoveCandidates != nil {
		return a.handleMoveResult(msg.SelectedIdx)
	}

	// Worktree dialog result — handle before other input dialogs.
	if a.pendingWorktree != nil {
		return a.handleWorktreeResult(msg.Input)
	}

	switch msg.Kind {
	case DialogConfirm:
		// Worktree cleanup confirmation
		if a.pendingWorktreeClean != nil {
			pw := a.pendingWorktreeClean
			repoDir := a.tree.Nodes[a.projectRoot()].WorkDir

			// Check if branch is merged. If not, require typing the name.
			if !gitBranchMerged(repoDir, pw.branch) {
				a.dialog = NewInputDialog(
					fmt.Sprintf("Branch %q is NOT merged! Type branch name to confirm removal", pw.branch),
					"",
				)
				a.initDialog(a.dialog)
				a.mode = ModeDialog
				// pendingWorktreeClean stays set — the input handler will pick it up.
				return a, nil
			}

			gitWorktreeRemove(repoDir, pw.workDir)
			a.pendingWorktreeClean = nil
			return a, nil
		}

		// Delete confirmation
		if a.pendingDelete != "" {
			node, _ := a.tree.Find(a.pendingDelete)
			isGroup := node != nil && node.IsGroup
			var wtClean *pendingWorktreeCleanState
			if isGroup && !node.IsManualGroup && node.WorkDir != "" {
				wtClean = &pendingWorktreeCleanState{
					workDir: node.WorkDir,
					branch:  node.Name,
				}
			}

			// Close descendant terminals before removing the node
			for _, id := range a.tree.Descendants(a.pendingDelete) {
				a.ptyManager.Close(id)
				a.treeView.SetRunning(id, false)
			}
			a.ptyManager.Close(a.pendingDelete)
			a.treeView.SetRunning(a.pendingDelete, false)
			a.tree.Remove(a.pendingDelete)
			a.treeView.Refresh()
			a.autoAttach()
			a.markDirty()
			a.pendingDelete = ""

			// If it was a worktree group, ask about cleaning up the worktree.
			if wtClean != nil {
				a.pendingWorktreeClean = wtClean
				a.dialog = NewConfirmDialog(
					"Remove worktree?",
					fmt.Sprintf("Also remove worktree at %s?", wtClean.workDir),
				)
				a.initDialog(a.dialog)
				a.mode = ModeDialog
				return a, nil
			}
		}

	case DialogInput:
		if a.pendingGroupParent != "" {
			parentID := a.pendingGroupParent
			a.pendingGroupParent = ""
			if msg.Input != "" {
				parent, ok := a.tree.Find(parentID)
				if !ok {
					return a, nil
				}
				group, err := a.tree.AddManualGroup(parentID, msg.Input, parent.WorkDir)
				if err != nil {
					return a, nil
				}
				a.treeView.Refresh()
				a.treeView.MoveTo(group.ID)
				a.markDirty()
			}
			return a, nil
		}

		// Unmerged worktree removal — requires typing branch name exactly.
		if a.pendingWorktreeClean != nil {
			pw := a.pendingWorktreeClean
			if msg.Input == pw.branch {
				gitWorktreeRemove(a.tree.Nodes[a.projectRoot()].WorkDir, pw.workDir)
			}
			a.pendingWorktreeClean = nil
			return a, nil
		}
		cursorNode := a.treeView.CursorNode()
		if cursorNode != nil && msg.Input != "" {
			a.tree.Rename(cursorNode.ID, msg.Input)
			a.treeView.Refresh()
			a.markDirty()
		}
	}

	return a, nil
}

// matchJumpShortcut checks if a keystroke matches a session jump shortcut.
// Returns the flat node index if matched. Group nodes are skipped
// (must match the skip logic in TreeView.Render).
func (a *App) matchJumpShortcut(keystroke string) (int, bool) {
	nodes := a.treeView.flatNodes
	scIdx := 0
	for i, fn := range nodes {
		if fn.Node.IsGroup {
			continue
		}
		_, ks := sessionShortcut(scIdx, a.cfg.General.JumpModifier, a.cfg.General.JumpAlphabet)
		if ks != "" && ks == keystroke {
			return i, true
		}
		scIdx++
	}
	return 0, false
}

func (a *App) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	m := msg.Mouse()

	// Determine which pane was clicked.
	treePaneEnd := 0
	if a.treeVisible {
		treePaneEnd = a.layout.TreePaneWidth
	}

	if a.treeVisible && m.X < treePaneEnd {
		// Click in tree pane — select the node at this row.
		a.clearSelection()
		if a.treeView.SetCursorRow(m.Y) {
			a.autoAttach()
		}
		if a.mode == ModeInsert {
			a.mode = ModeNormal
		}
		return a, nil
	}

	// Click in terminal pane — start selection tracking.
	// Switch to normal mode so copy/scroll keys work during selection.
	// Snapshot scrollback length so adjustScrollForNewContent can freeze the view.
	termCol, termRow := a.screenToTermCoords(m.X, m.Y)
	a.selection = &Selection{
		StartRow: termRow, StartCol: termCol,
		EndRow: termRow, EndCol: termCol,
		Active:       true,
		ScrollOffset: a.scrollOffset,
	}
	a.lastScrollbackLen = a.ptyManager.ScrollbackLen(a.tree.Active)
	if a.mode == ModeInsert {
		a.selectionPrevMode = ModeInsert
		a.mode = ModeNormal
	}

	return a, nil
}

func (a *App) handleMouseMotion(msg tea.MouseMotionMsg) (tea.Model, tea.Cmd) {
	if a.selection == nil || !a.selection.Active {
		return a, nil
	}
	m := msg.Mouse()
	termCol, termRow := a.screenToTermCoords(m.X, m.Y)
	a.selection.EndRow = termRow
	a.selection.EndCol = termCol
	return a, nil
}

func (a *App) handleMouseRelease(msg tea.MouseReleaseMsg) (tea.Model, tea.Cmd) {
	if a.selection == nil || !a.selection.Active {
		return a, nil
	}
	a.selection.Active = false

	m := msg.Mouse()
	termCol, termRow := a.screenToTermCoords(m.X, m.Y)
	a.selection.EndRow = termRow
	a.selection.EndCol = termCol

	sr, sc, er, ec := a.selection.Normalized()
	if sr == er && sc == ec {
		// Just a click, not a drag — clear selection and enter insert mode.
		a.selection = nil
		a.selectionPrevMode = 0
		a.enterInsertIfRunning()
		return a, nil
	}

	// Selection stays visible; user presses copy key to yank.
	return a, nil
}

// screenToTermCoords converts screen coordinates to terminal-pane-relative
// coordinates, clamped to valid range.
func (a *App) screenToTermCoords(screenX, screenY int) (termCol, termRow int) {
	offset := a.layout.TreePaneWidth
	if a.treeVisible {
		offset++ // divider
	}
	termCol = screenX - offset
	termRow = screenY
	if termCol < 0 {
		termCol = 0
	}
	if termCol >= a.layout.TermPaneWidth {
		termCol = a.layout.TermPaneWidth - 1
	}
	if termRow < 0 {
		termRow = 0
	}
	if termRow >= a.layout.ContentHeight {
		termRow = a.layout.ContentHeight - 1
	}
	return
}

// enterInsertIfRunning enters insert mode if the cursor is on a running session.
func (a *App) enterInsertIfRunning() {
	if a.mode == ModeNormal || a.mode == ModePrefix {
		cursorNode := a.treeView.CursorNode()
		if cursorNode != nil && !cursorNode.IsRoot && !cursorNode.IsGroup &&
			a.ptyManager.IsRunning(cursorNode.ID) {
			a.tree.SetActive(cursorNode.ID)
			a.clearNodeNotifications(cursorNode.ID)
			a.mode = ModeInsert
		}
	}
}

// clearSelection removes the active selection and restores the previous mode.
func (a *App) clearSelection() {
	if a.selection == nil {
		return
	}
	a.selection = nil
	if a.selectionPrevMode == ModeInsert {
		a.mode = ModeInsert
		a.selectionPrevMode = 0
	}
}

// copySelection extracts the selected text using the original scroll offset,
// copies it to the clipboard, and clears the selection.
func (a *App) copySelection() {
	if a.selection == nil {
		return
	}
	sr, sc, er, ec := a.selection.Normalized()
	text := a.ptyManager.ExtractText(a.tree.Active, a.selection.ScrollOffset, a.layout.ContentHeight, sr, sc, er, ec)
	if text != "" {
		copyToClipboard(text)
	}
	a.clearSelection()
}

// autoAttach sets the active session to the cursor node when auto_attach is enabled.
// This makes the terminal pane follow cursor navigation without pressing Enter.
func (a *App) autoAttach() {
	if !a.cfg.General.AutoAttach {
		return
	}
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return
	}
	if a.tree.Active != cursorNode.ID {
		a.scrollOffset = 0 // reset scroll when switching sessions
	}
	a.tree.SetActive(cursorNode.ID)
	a.clearNodeNotifications(cursorNode.ID)
	a.markDirty()
}

func (a *App) enterSession() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot {
		return a, nil
	}

	// In global mode, project group nodes trigger tmux switch.
	if a.globalMode && cursorNode.IsGroup {
		return a.switchToTmuxSession(cursorNode)
	}

	if cursorNode.IsGroup {
		return a, nil
	}

	a.tree.SetActive(cursorNode.ID)
	a.clearNodeNotifications(cursorNode.ID)
	a.scrollOffset = 0

	if !a.globalMode {
		a.markDirty()
	}

	// If terminal is already running, just switch to insert mode
	if a.ptyManager.IsRunning(cursorNode.ID) {
		a.clearNodeNotifications(cursorNode.ID)
		a.mode = ModeInsert
		return a, nil
	}

	// Historical stopped sessions are restored explicitly via restore_session.
	if cursorNode.HasHistory {
		a.mode = ModeNormal
		return a, nil
	}

	// Launch a new, never-started session.
	a.mode = ModeInsert
	return a, a.launchSession(cursorNode, nil, false)
}

// openProject switches to the tmux session of the project owning the
// cursor node without moving the selection.
func (a *App) openProject() (tea.Model, tea.Cmd) {
	cursorNode := a.treeView.CursorNode()
	if cursorNode == nil || cursorNode.IsRoot || !InTmux() {
		return a, nil
	}

	// Determine the project WorkDir.
	var workDir string
	if a.globalMode {
		// Walk up to the depth-0 project group.
		var group *model.TreeNode
		if cursorNode.IsGroup {
			group = cursorNode
		} else {
			group = a.tree.FindEnclosingGroup(cursorNode.ID)
		}
		// Walk up past worktree groups to the project group.
		for group != nil && group.ParentID != a.tree.Root {
			parent, ok := a.tree.Nodes[group.ParentID]
			if !ok || !parent.IsGroup {
				break
			}
			group = parent
		}
		if group != nil {
			workDir = group.WorkDir
		}
	} else {
		// Single-project mode: use the project root's WorkDir.
		workDir = a.tree.Nodes[a.projectRoot()].WorkDir
	}

	if workDir == "" {
		return a, nil
	}
	session := TmuxSessionForDir(workDir)
	if session == "" {
		return a, nil
	}
	return a, func() tea.Msg {
		SwitchTmuxSession(session)
		return nil
	}
}

func (a *App) switchToTmuxSession(node *model.TreeNode) (tea.Model, tea.Cmd) {
	a.tree.SetActive(node.ID)
	a.scrollOffset = 0

	if !InTmux() {
		return a, nil
	}
	session := TmuxSessionForDir(node.WorkDir)
	if session == "" {
		return a, nil
	}
	return a, func() tea.Msg {
		SwitchTmuxSession(session)
		return nil
	}
}

// initDialog configures a dialog with the app's style settings and terminal width.
func (a *App) initDialog(d *Dialog) {
	d.SetWidth(a.layout.TermPaneWidth)
	d.SetConfig(&a.cfg.Style.Dialog)
}

func (a *App) launchSession(node *model.TreeNode, parentNode *model.TreeNode, brandNew bool) tea.Cmd {
	// In global mode, ensure a daemon is running for this project's workDir.
	// If the multiplexer has no manager for the node's prefix, start one lazily.
	if a.globalMode {
		if err := a.ensureGlobalDaemon(node); err != nil {
			return nil
		}
	}

	// brandNew=true only when we just created this node (prefix+c or prefix+f).
	// On restart/resume, brandNew=false so we use the tool's resume command.
	l := a.launcherFor(node)
	if l == nil {
		return nil
	}
	cmd := l.BuildCmd(node, parentNode, brandNew)

	nodeID := node.ID
	opts := &pty.LaunchOptions{
		Env: cmd.Env,
		OnTitle: func(title string) {
			a.titleCh <- TermTitleMsg{NodeID: nodeID, Title: title}
		},
	}

	err := a.ptyManager.Launch(node.ID, a.layout.TermPaneWidth, a.layout.ContentHeight, cmd.Path, cmd.Args[1:], cmd.Dir, opts)
	if err != nil {
		return nil
	}

	a.treeView.SetRunning(node.ID, true)
	if node.ManualStopped {
		node.ManualStopped = false
		a.markDirty()
	}
	if !node.HasHistory {
		node.HasHistory = true
		a.markDirty()
	}
	a.mode = ModeInsert
	return nil
}

// ensureGlobalDaemon ensures a daemon is running for the project that owns
// the given node. If the multiplexer has no manager for the node's prefix,
// it starts a daemon via EnsureDaemon and registers the new manager.
// Uses the project root workDir (not the node's workDir, which may be a
// worktree subdirectory) so the daemon hash matches the prefix.
func (a *App) ensureGlobalDaemon(node *model.TreeNode) error {
	mux, ok := a.ptyManager.(*MultiplexSessionManager)
	if !ok {
		return nil
	}

	prefix := extractPrefix(node.ID)
	if prefix == "" {
		return nil
	}

	// Fast path: check under read lock whether a manager already exists.
	mux.mu.RLock()
	_, hasManager := mux.managers[prefix]
	mux.mu.RUnlock()
	if hasManager {
		return nil
	}

	// Resolve the project root workDir — must match the prefix hash.
	projRootNode := a.tree.Nodes[a.projectRoot()]
	workDir := projRootNode.WorkDir

	client, err := daemon.EnsureDaemon(workDir)
	if err != nil {
		return err
	}

	mgr := daemon.NewRemoteManager(client, workDir)

	// Double-check under write lock: another goroutine may have won the race
	// and already registered a manager while we were starting the daemon.
	mux.mu.Lock()
	if _, hasManager := mux.managers[prefix]; hasManager {
		mux.mu.Unlock()
		// Discard the duplicate manager; the first one wins.
		return nil
	}
	mux.mu.Unlock()
	mux.AddManager(prefix, mgr)

	// Save initial state so the daemon is discoverable next time.
	store, err := state.NewStore(workDir)
	if err == nil && !store.Exists() {
		store.Save(model.NewTree(workDir))
	}

	return nil
}

// extractPrefix extracts the 6-char hash prefix from a global node ID.
// Returns "" if the ID has no prefix.
func extractPrefix(id model.NodeID) string {
	s := string(id)
	if idx := strings.Index(s, "_"); idx > 0 {
		return s[:idx]
	}
	return ""
}

func (a *App) quit() (tea.Model, tea.Cmd) {
	a.quitting = true
	if a.sessionWatcher != nil {
		a.sessionWatcher.Close()
	}
	a.ptyManager.Disconnect()
	if a.store != nil {
		a.store.Save(a.tree)
	}
	return a, tea.Quit
}

func (a *App) markDirty() {
	a.dirty = true
}

// SetRunning marks a node as running in the tree view (for state restore).
func (a *App) SetRunning(id model.NodeID, running bool) {
	a.treeView.SetRunning(id, running)
}

// View implements tea.Model.
func (a *App) View() tea.View {
	if a.quitting {
		return tea.NewView("Goodbye!")
	}

	if a.width == 0 || a.height == 0 {
		return tea.NewView("Loading...")
	}

	var main string

	if a.treeVisible {
		treeContent := a.treeView.Render()
		divider := a.renderDivider()
		termContent := a.renderTerminalPane()
		main = lipgloss.JoinHorizontal(lipgloss.Top, treeContent, divider, termContent)
	} else {
		main = a.renderTerminalPane()
	}

	// Get active node for status bar
	var activeNode *model.TreeNode
	if n, ok := a.tree.Find(a.tree.Active); ok {
		activeNode = n
	}

	hasQueue := activeNode != nil && a.queuedMessages[activeNode.ID] != ""
	status := a.statusBar.Render(a.mode, activeNode, a.keymap.Prefix(), hasQueue)

	// Overlay queue box, command palette, help popup, or dialog if active.
	if a.queueBoxActive() {
		queueContent := a.queueBox.Render()
		centered := lipgloss.Place(
			a.width,
			a.layout.ContentHeight,
			lipgloss.Center,
			lipgloss.Center,
			queueContent,
		)
		main = centered
	} else if a.commandPaletteActive() {
		paletteContent := a.palette.Render()
		centered := lipgloss.Place(
			a.width,
			a.layout.ContentHeight,
			lipgloss.Center,
			lipgloss.Top,
			paletteContent,
		)
		main = centered
	} else if a.helpPopupActive() {
		helpContent := a.helpPopup.Render()
		centered := lipgloss.Place(
			a.width,
			a.layout.ContentHeight,
			lipgloss.Center,
			lipgloss.Center,
			helpContent,
		)
		main = centered
	} else if a.dialog != nil && a.dialog.Active() {
		dialogContent := a.dialog.Render()
		// Center the dialog over the terminal pane area
		centeredDialog := lipgloss.Place(
			a.layout.TermPaneWidth,
			a.layout.ContentHeight,
			lipgloss.Center,
			lipgloss.Center,
			dialogContent,
		)
		if a.treeVisible {
			treeContent := a.treeView.Render()
			divider := a.renderDivider()
			main = lipgloss.JoinHorizontal(lipgloss.Top, treeContent, divider, centeredDialog)
		} else {
			main = centeredDialog
		}
	}

	full := lipgloss.JoinVertical(lipgloss.Left, main, status)

	v := tea.NewView(full)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion

	// Show terminal cursor in insert mode at the VT emulator's cursor position.
	if a.mode == ModeInsert && a.scrollOffset == 0 {
		if cx, cy, ok := a.ptyManager.CursorPosition(a.tree.Active); ok {
			// Offset by the tree pane + divider.
			xOffset := 0
			if a.treeVisible {
				xOffset = a.layout.TreePaneWidth + 1 // +1 for divider
			}
			v.Cursor = tea.NewCursor(xOffset+cx, cy)
		}
	}

	return v
}

func (a *App) renderDivider() string {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(a.cfg.Style.Tree.Divider))
	var b strings.Builder
	for i := 0; i < a.layout.ContentHeight; i++ {
		b.WriteString(style.Render("│"))
		if i < a.layout.ContentHeight-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

const scrollStep = 3

func (a *App) scrollUp() {
	maxOffset := a.ptyManager.ScrollbackLen(a.tree.Active)
	a.scrollOffset += scrollStep
	if a.scrollOffset > maxOffset {
		a.scrollOffset = maxOffset
	}
	a.lastScrollbackLen = a.ptyManager.ScrollbackLen(a.tree.Active)
}

func (a *App) scrollDown() {
	a.scrollOffset -= scrollStep
	if a.scrollOffset < 0 {
		a.scrollOffset = 0
	}
	if a.scrollOffset > 0 {
		a.lastScrollbackLen = a.ptyManager.ScrollbackLen(a.tree.Active)
	}
}

// adjustScrollForNewContent compensates scrollOffset when new lines are added
// to the scrollback buffer while the user is scrolled up, keeping the viewed
// content stable. Also freezes the view when a selection is active.
func (a *App) adjustScrollForNewContent() {
	if a.scrollOffset <= 0 && a.selection == nil {
		return
	}
	currentLen := a.ptyManager.ScrollbackLen(a.tree.Active)
	delta := currentLen - a.lastScrollbackLen
	if delta > 0 {
		a.scrollOffset += delta
		// Adjust selection's saved scroll offset so the rendering delta
		// stays the same and the highlight doesn't drift.
		if a.selection != nil {
			a.selection.ScrollOffset += delta
		}
		a.lastScrollbackLen = currentLen
	}
}

func (a *App) renderTerminalPane() string {
	width := a.layout.TermPaneWidth
	height := a.layout.ContentHeight

	if width <= 0 || height <= 0 {
		return ""
	}

	queuePreview := a.renderQueuePreview(width)
	queueHeight := lipgloss.Height(queuePreview)
	termHeight := height - queueHeight
	if termHeight < 1 {
		termHeight = height
		queuePreview = ""
		queueHeight = 0
	}
	termContent := a.renderTerminalContent(width, termHeight)
	if queuePreview == "" {
		return termContent
	}
	return lipgloss.JoinVertical(lipgloss.Left, termContent, queuePreview)
}

func (a *App) renderTerminalContent(width, height int) string {
	termStyle := lipgloss.NewStyle().Width(width).Height(height).MaxWidth(width).MaxHeight(height)

	active := a.tree.Active

	// If there's a selection, render with highlighting.
	if a.selection != nil {
		sr, sc, er, ec := a.selection.Normalized()
		// Adjust row coordinates for any scrolling since the selection was made.
		delta := a.scrollOffset - a.selection.ScrollOffset
		sr += delta
		er += delta
		if content, ok := a.ptyManager.RenderWithSelection(active, a.scrollOffset, height, sr, sc, er, ec); ok && content != "" {
			return termStyle.Render(content)
		}
	}

	// Render with scrollback offset if scrolling, otherwise use cached content
	if a.scrollOffset > 0 {
		if content, ok := a.ptyManager.RenderScrollback(active, a.scrollOffset, height); ok && content != "" {
			return termStyle.Render(content)
		}
	}
	if content, ok := a.ptyManager.GetCachedContent(active); ok && content != "" {
		return termStyle.Render(content)
	}

	// No active terminal - show placeholder
	activeNode, _ := a.tree.Find(a.tree.Active)

	var placeholder string
	if activeNode != nil && activeNode.IsRoot && a.globalMode {
		placeholder = "No running am instances found.\nStart am in a project directory first."
	} else if activeNode != nil && activeNode.IsRoot {
		placeholder = "Press " + a.keymap.Prefix() + "+c to create a new session"
	} else if activeNode != nil && activeNode.IsGroup && a.globalMode {
		tmuxHint := ""
		if InTmux() {
			if session := TmuxSessionForDir(activeNode.WorkDir); session != "" {
				tmuxHint = "\n\n  Press Enter to switch to tmux session: " + session
			} else {
				tmuxHint = "\n\n  No tmux session found for this project"
			}
		}
		placeholder = "⎇ Project: " + activeNode.Name + "\n" +
			"  Directory: " + activeNode.WorkDir + tmuxHint
	} else if activeNode != nil && activeNode.IsGroup {
		placeholder = "⎇ Worktree: " + activeNode.Name + "\n" +
			"  Directory: " + activeNode.WorkDir + "\n\n" +
			"  Press " + a.keymap.Prefix() + "+c to create a session in this worktree"
	} else if activeNode != nil && a.globalMode {
		placeholder = "Session: " + activeNode.Name + "\n" +
			"  Directory: " + activeNode.WorkDir
	} else if activeNode != nil && activeNode.HasHistory && !a.ptyManager.IsRunning(activeNode.ID) {
		restoreKey := a.cfg.Keys.GetBinding(config.ActionRestoreSession)
		if restoreKey == "" {
			restoreKey = "restore_session"
		}
		placeholder = "Session stopped\n\nPress " + restoreKey + " to restore"
	} else if activeNode != nil {
		placeholder = "Press Enter to start session"
	} else {
		placeholder = "No session selected"
	}

	phStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(a.cfg.Style.Tree.Placeholder)).
		Align(lipgloss.Center)
	return phStyle.
		Width(width).
		Height(height).
		Render(placeholder)
}

func (a *App) renderQueuePreview(width int) string {
	allEntries := a.queueEntries()
	entries := allEntries
	if width <= 0 {
		return ""
	}
	if len(entries) > 3 {
		entries = entries[:3]
	}
	key := a.cfg.Keys.GetBinding(config.ActionQueueMessage)
	if key == "" {
		key = "q"
	}
	innerWidth := width - 4
	if innerWidth < 8 {
		return ""
	}
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#7D8575"))
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A6E3A1"))
	var b strings.Builder
	hint := fmt.Sprintf("No queued messages (%s to queue)", key)
	if len(allEntries) > 0 {
		hint = fmt.Sprintf("Queued messages (%s to edit)", key)
	}
	if len(allEntries) > len(entries) {
		hint = fmt.Sprintf("Queued messages (%s to edit, +%d more)", key, len(allEntries)-len(entries))
	}
	b.WriteString(titleStyle.Render(truncateDisplay(hint, innerWidth)))
	for _, entry := range entries {
		b.WriteString("\n")
		line := fmt.Sprintf("• %s: %s", entry.Name, entry.Message)
		b.WriteString(dimStyle.Render(truncateDisplay(line, innerWidth)))
	}
	return lipgloss.NewStyle().
		Width(width).
		MaxWidth(width).
		Border(lipgloss.NormalBorder(), true, false, false, false).
		BorderForeground(lipgloss.Color("#30342C")).
		Padding(0, 1).
		Render(b.String())
}
