package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
	"github.com/gngeorgiev/am/internal/version"
)

// Server is the daemon process that holds PTY sessions.
type Server struct {
	managers   map[string]*pty.Manager
	managersMu sync.Mutex
	listener   net.Listener
	workDir    string
	socketPath string
	pidPath    string

	cfg           *config.Config
	cfgMu         sync.RWMutex
	configPath    string
	configModTime time.Time
	configSize    int64
	configExists  bool

	clients   map[*clientConn]bool
	clientsMu sync.Mutex

	queueMu        sync.Mutex
	queuedMessages map[string]map[model.NodeID]string
	queuePaused    map[string]bool
	queueTrees     map[string]*model.Tree
	queueClaims    map[string][]QueueClaimData
	notifications  notificationLimiter
	activity       harnessActivityTracker

	clientCount atomic.Int32
	cancel      context.CancelFunc
}

// clientConn represents a connected TUI client.
type clientConn struct {
	conn       net.Conn
	writer     *bufio.Writer
	writerMu   sync.Mutex
	subscribed bool
}

func (cc *clientConn) sendEvent(evt Event) {
	if !cc.subscribed {
		return
	}
	cc.writerMu.Lock()
	defer cc.writerMu.Unlock()
	writeJSON(cc.writer, evt)
}

// NewServer creates the singleton daemon server.
func NewServer(workDir string) (*Server, error) {
	sockPath, err := SocketPath(workDir)
	if err != nil {
		return nil, err
	}
	pidPath, err := PidFilePath(workDir)
	if err != nil {
		return nil, err
	}
	daemonDir, err := DaemonDir()
	if err != nil {
		return nil, err
	}

	// Ensure daemon dir exists
	if err := os.MkdirAll(daemonDir, 0o755); err != nil {
		return nil, fmt.Errorf("create daemon dir: %w", err)
	}

	// Remove stale socket
	os.Remove(sockPath)

	listener, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", sockPath, err)
	}

	// Write PID file
	if err := os.WriteFile(pidPath, []byte(fmt.Sprintf("%d", os.Getpid())), 0o644); err != nil {
		listener.Close()
		return nil, fmt.Errorf("write pid file: %w", err)
	}

	srv := &Server{
		managers:       make(map[string]*pty.Manager),
		listener:       listener,
		workDir:        workDir,
		socketPath:     sockPath,
		pidPath:        pidPath,
		clients:        make(map[*clientConn]bool),
		queuedMessages: make(map[string]map[model.NodeID]string),
		queuePaused:    make(map[string]bool),
		queueTrees:     make(map[string]*model.Tree),
		queueClaims:    make(map[string][]QueueClaimData),
	}
	srv.initConfig()
	return srv, nil
}

// Run starts the accept loop. Blocks until context is cancelled or shutdown.
func (s *Server) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	defer s.cleanup()

	log.Printf("daemon started for %s (socket: %s)", s.workDir, s.socketPath)

	if s.cfg == nil {
		s.initConfig()
	}
	go func() {
		<-ctx.Done()
		s.listener.Close()
	}()
	go s.idleWatcher(ctx)
	go s.configWatcher(ctx.Done())

	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				log.Printf("accept error: %v", err)
				continue
			}
		}
		go s.handleConn(ctx, conn)
	}
}

func (s *Server) cleanup() {
	s.listener.Close()
	os.Remove(s.socketPath)
	os.Remove(s.pidPath)
	s.managersMu.Lock()
	for _, mgr := range s.managers {
		mgr.CloseAll()
	}
	s.managersMu.Unlock()
	log.Println("daemon stopped")
}

// idleWatcher shuts down the daemon if no clients and no sessions for 30s.
func (s *Server) idleWatcher(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	var idleSince time.Time

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			clients := s.clientCount.Load()
			sessions := len(s.runningIDsAll())
			if clients == 0 && sessions == 0 {
				if idleSince.IsZero() {
					idleSince = time.Now()
				} else if time.Since(idleSince) > 30*time.Second {
					log.Println("idle timeout, shutting down")
					s.cancel()
					s.listener.Close()
					return
				}
			} else {
				idleSince = time.Time{}
			}
		}
	}
}

func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	cc := &clientConn{
		conn:   conn,
		writer: bufio.NewWriter(conn),
	}

	s.clientsMu.Lock()
	s.clients[cc] = true
	s.clientsMu.Unlock()
	s.clientCount.Add(1)

	defer func() {
		conn.Close()
		s.clientsMu.Lock()
		delete(s.clients, cc)
		s.clientsMu.Unlock()
		s.clientCount.Add(-1)
	}()

	reader := bufio.NewReader(conn)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		line, err := readJSON(reader)
		if err != nil {
			return
		}

		var req Request
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}

		resp := s.dispatch(cc, req)
		cc.writerMu.Lock()
		writeJSON(cc.writer, resp)
		cc.writerMu.Unlock()
	}
}

func (s *Server) managerFor(workDir string) *pty.Manager {
	if workDir == "" {
		workDir = s.workDir
	}
	s.managersMu.Lock()
	defer s.managersMu.Unlock()
	mgr := s.managers[workDir]
	if mgr == nil {
		mgr = pty.NewManager()
		s.managers[workDir] = mgr
	}
	return mgr
}

func (s *Server) managerIfExists(workDir string) *pty.Manager {
	if workDir == "" {
		workDir = s.workDir
	}
	s.managersMu.Lock()
	defer s.managersMu.Unlock()
	return s.managers[workDir]
}

func (s *Server) runningIDsAll() []model.NodeID {
	s.managersMu.Lock()
	defer s.managersMu.Unlock()
	var ids []model.NodeID
	for _, mgr := range s.managers {
		ids = append(ids, mgr.RunningIDs()...)
	}
	return ids
}

func (s *Server) dispatch(cc *clientConn, req Request) Response {
	mkResp := func(data any, err error) Response {
		if err != nil {
			return Response{ID: req.ID, Error: err.Error()}
		}
		raw, _ := json.Marshal(data)
		return Response{ID: req.ID, Data: raw}
	}

	switch req.Method {
	case MethodPing:
		return mkResp(BoolData{Result: true}, nil)

	case MethodGetCommit:
		return mkResp(TextData{Text: version.Commit}, nil)

	case MethodGetConfig:
		s.reloadConfigIfChanged()
		return mkResp(ConfigData{Config: s.currentConfig()}, nil)

	case MethodSubscribe:
		cc.subscribed = true
		return mkResp(nil, nil)

	case MethodShutdown:
		go func() {
			time.Sleep(100 * time.Millisecond)
			s.cancel()
			s.listener.Close()
		}()
		return mkResp(nil, nil)

	case MethodLaunch:
		var p LaunchParams
		json.Unmarshal(req.Params, &p)
		processDir := p.ProcessDir
		if processDir == "" {
			processDir = p.WorkDir
		}
		opts := &pty.LaunchOptions{
			Env: p.Env,
			OnTitle: func(title string) {
				s.broadcastEvent(Event{
					Type: EventTitleChanged,
					Data: mustMarshal(TitleChangedData{WorkDir: p.WorkDir, NodeID: p.NodeID, Title: title}),
				})
			},
			OnOutput: func(text string) {
				status := s.updateHarnessStatusForOutput(p.WorkDir, p.NodeID, text)
				s.broadcastEvent(Event{
					Type: EventSessionOutput,
					Data: mustMarshal(sessionOutputEvent(p.WorkDir, p.NodeID, text, s.currentConfig(), status)),
				})
				s.tryDeliverQueuedMessages(p.WorkDir)
			},
			OnExit: func(content string) {
				s.setHarnessStatus(p.WorkDir, p.NodeID, HarnessStatusStopped)
				if strings.Contains(content, "No conversation found") {
					s.broadcastEvent(Event{
						Type: EventSessionInvalid,
						Data: mustMarshal(SessionExitedData{WorkDir: p.WorkDir, NodeID: p.NodeID}),
					})
				} else {
					s.broadcastEvent(Event{
						Type: EventSessionExited,
						Data: mustMarshal(SessionExitedData{WorkDir: p.WorkDir, NodeID: p.NodeID}),
					})
				}
			},
		}
		err := s.managerFor(p.WorkDir).Launch(p.NodeID, p.Width, p.Height, p.Command, p.Args, processDir, opts)
		if err == nil {
			s.setHarnessStatus(p.WorkDir, p.NodeID, HarnessStatusIdle)
		}
		return mkResp(nil, err)

	case MethodWriteInput:
		var p WriteInputParams
		json.Unmarshal(req.Params, &p)
		s.activity.recordInput(s.normalizeWorkDir(p.WorkDir), p.NodeID, p.Input)
		s.managerFor(p.WorkDir).WriteInput(p.NodeID, p.Input)
		return mkResp(nil, nil)

	case MethodQueueMessage:
		var p QueueMessageParams
		json.Unmarshal(req.Params, &p)
		if p.Tree != nil {
			s.setQueueTree(p.WorkDir, p.Tree)
		}
		s.setQueuedMessage(p.WorkDir, p.NodeID, p.Message)
		s.tryDeliverQueuedMessage(p.WorkDir, p.NodeID)
		return mkResp(nil, nil)

	case MethodQueuedMessages:
		var p ProjectParam
		json.Unmarshal(req.Params, &p)
		return mkResp(QueuedMessagesData{Messages: s.queuedMessagesSnapshot(p.WorkDir), Claims: s.queueClaimsSnapshot(p.WorkDir)}, nil)

	case MethodQueuePause:
		var p QueuePauseParams
		json.Unmarshal(req.Params, &p)
		s.setQueuePaused(p.WorkDir, p.Paused)
		if !p.Paused {
			s.tryDeliverQueuedMessages(p.WorkDir)
		}
		return mkResp(nil, nil)

	case MethodQueueTree:
		var p QueueTreeParams
		json.Unmarshal(req.Params, &p)
		s.setQueueTree(p.WorkDir, p.Tree)
		s.tryDeliverQueuedMessages(p.WorkDir)
		return mkResp(nil, nil)

	case MethodNotify:
		var p NotificationParams
		json.Unmarshal(req.Params, &p)
		s.notify(p)
		return mkResp(nil, nil)

	case MethodResize:
		var p ResizeParams
		json.Unmarshal(req.Params, &p)
		s.managerFor(p.WorkDir).ResizePTY(p.NodeID, p.Width, p.Height)
		return mkResp(nil, nil)

	case MethodGetCached:
		var p NodeIDParam
		json.Unmarshal(req.Params, &p)
		content, found := s.managerFor(p.WorkDir).GetCachedContent(p.NodeID)
		return mkResp(CachedContentData{Content: content, Found: found}, nil)

	case MethodCursorPosition:
		var p NodeIDParam
		json.Unmarshal(req.Params, &p)
		x, y, ok := s.managerFor(p.WorkDir).CursorPosition(p.NodeID)
		return mkResp(CursorPositionData{X: x, Y: y, OK: ok}, nil)

	case MethodScrollbackLen:
		var p NodeIDParam
		json.Unmarshal(req.Params, &p)
		return mkResp(IntData{Value: s.managerFor(p.WorkDir).ScrollbackLen(p.NodeID)}, nil)

	case MethodRenderScrollback:
		var p ScrollbackParams
		json.Unmarshal(req.Params, &p)
		content, found := s.managerFor(p.WorkDir).RenderScrollback(p.NodeID, p.Offset, p.Height)
		return mkResp(CachedContentData{Content: content, Found: found}, nil)

	case MethodRenderWithSelection:
		var p SelectionParams
		json.Unmarshal(req.Params, &p)
		content, found := s.managerFor(p.WorkDir).RenderWithSelection(p.NodeID, p.Offset, p.Height, p.StartRow, p.StartCol, p.EndRow, p.EndCol)
		return mkResp(CachedContentData{Content: content, Found: found}, nil)

	case MethodExtractText:
		var p SelectionParams
		json.Unmarshal(req.Params, &p)
		text := s.managerFor(p.WorkDir).ExtractText(p.NodeID, p.Offset, p.Height, p.StartRow, p.StartCol, p.EndRow, p.EndCol)
		return mkResp(TextData{Text: text}, nil)

	case MethodIsRunning:
		var p NodeIDParam
		json.Unmarshal(req.Params, &p)
		return mkResp(BoolData{Result: s.managerFor(p.WorkDir).IsRunning(p.NodeID)}, nil)

	case MethodHasEverRun:
		var p NodeIDParam
		json.Unmarshal(req.Params, &p)
		return mkResp(BoolData{Result: s.managerFor(p.WorkDir).HasEverRun(p.NodeID)}, nil)

	case MethodRunningIDs:
		var p ProjectParam
		json.Unmarshal(req.Params, &p)
		var ids []model.NodeID
		if p.WorkDir == "" {
			ids = s.runningIDsAll()
		} else if mgr := s.managerIfExists(p.WorkDir); mgr != nil {
			ids = mgr.RunningIDs()
		}
		if ids == nil {
			ids = []model.NodeID{}
		}
		return mkResp(RunningIDsData{IDs: ids}, nil)

	case MethodSessionStatuses:
		var p ProjectParam
		json.Unmarshal(req.Params, &p)
		return mkResp(SessionStatusesData{Statuses: s.sessionStatuses(p.WorkDir)}, nil)

	case MethodClose:
		var p NodeIDParam
		json.Unmarshal(req.Params, &p)
		err := s.managerFor(p.WorkDir).Close(p.NodeID)
		if err == nil {
			s.setHarnessStatus(p.WorkDir, p.NodeID, HarnessStatusStopped)
		}
		return mkResp(nil, err)

	case MethodCloseAll:
		var p ProjectParam
		json.Unmarshal(req.Params, &p)
		if p.WorkDir == "" {
			s.managersMu.Lock()
			var workDirs []string
			for workDir, mgr := range s.managers {
				mgr.CloseAll()
				workDirs = append(workDirs, workDir)
			}
			s.managersMu.Unlock()
			for _, workDir := range workDirs {
				for nodeID := range s.sessionStatuses(workDir) {
					s.setHarnessStatus(workDir, nodeID, HarnessStatusStopped)
				}
			}
		} else {
			s.managerFor(p.WorkDir).CloseAll()
			for nodeID := range s.sessionStatuses(p.WorkDir) {
				s.setHarnessStatus(p.WorkDir, nodeID, HarnessStatusStopped)
			}
		}
		return mkResp(nil, nil)

	default:
		return Response{ID: req.ID, Error: fmt.Sprintf("unknown method: %s", req.Method)}
	}
}

func (s *Server) broadcastEvent(evt Event) {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	for cc := range s.clients {
		cc.sendEvent(evt)
	}
}

func (s *Server) normalizeWorkDir(workDir string) string {
	if workDir == "" {
		return s.workDir
	}
	return workDir
}

func (s *Server) ensureQueueMaps() {
	if s.queuedMessages == nil {
		s.queuedMessages = make(map[string]map[model.NodeID]string)
	}
	if s.queuePaused == nil {
		s.queuePaused = make(map[string]bool)
	}
	if s.queueTrees == nil {
		s.queueTrees = make(map[string]*model.Tree)
	}
	if s.queueClaims == nil {
		s.queueClaims = make(map[string][]QueueClaimData)
	}
}

func (s *Server) setQueueTree(workDir string, tree *model.Tree) {
	workDir = s.normalizeWorkDir(workDir)
	s.queueMu.Lock()
	s.ensureQueueMaps()
	s.queueTrees[workDir] = tree
	s.queueMu.Unlock()
}

func (s *Server) setQueuedMessage(workDir string, nodeID model.NodeID, message string) {
	workDir = s.normalizeWorkDir(workDir)
	message = strings.TrimSpace(message)
	s.queueMu.Lock()
	s.ensureQueueMaps()
	if message == "" {
		if queue := s.queuedMessages[workDir]; queue != nil {
			delete(queue, nodeID)
		}
	} else {
		if s.queuedMessages[workDir] == nil {
			s.queuedMessages[workDir] = make(map[model.NodeID]string)
		}
		s.queuedMessages[workDir][nodeID] = message
	}
	s.queueMu.Unlock()
	s.broadcastQueueChanged(workDir)
}

func (s *Server) setQueuePaused(workDir string, paused bool) {
	workDir = s.normalizeWorkDir(workDir)
	s.queueMu.Lock()
	s.ensureQueueMaps()
	s.queuePaused[workDir] = paused
	s.queueMu.Unlock()
}

func (s *Server) queuedMessagesSnapshot(workDir string) map[model.NodeID]string {
	workDir = s.normalizeWorkDir(workDir)
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	s.ensureQueueMaps()
	queue := s.queuedMessages[workDir]
	out := make(map[model.NodeID]string, len(queue))
	for nodeID, msg := range queue {
		out[nodeID] = msg
	}
	return out
}

func (s *Server) tryDeliverQueuedMessages(workDir string) {
	for nodeID := range s.queuedMessagesSnapshot(workDir) {
		s.tryDeliverQueuedMessage(workDir, nodeID)
	}
}

func (s *Server) tryDeliverQueuedMessage(workDir string, nodeID model.NodeID) {
	workDir = s.normalizeWorkDir(workDir)
	pattern := s.currentConfig().General.QueuePromptPattern
	if pattern == "" {
		return
	}

	s.queueMu.Lock()
	s.ensureQueueMaps()
	if s.queuePaused[workDir] {
		s.queueMu.Unlock()
		return
	}
	msg := s.queuedMessages[workDir][nodeID]
	targets := s.queueTargetsLocked(workDir, nodeID)
	s.queueMu.Unlock()
	if msg == "" {
		return
	}

	mgr := s.managerIfExists(workDir)
	if mgr == nil {
		return
	}
	for _, targetID := range targets {
		if s.activity.status(workDir, targetID) == HarnessStatusActive {
			continue
		}
		content, ok := mgr.GetCachedContent(targetID)
		if !ok || !strings.Contains(content, pattern) {
			continue
		}
		mgr.WriteInput(targetID, msg+"\r")
		s.queueMu.Lock()
		if s.queuedMessages[workDir][nodeID] == msg {
			delete(s.queuedMessages[workDir], nodeID)
			s.appendQueueClaimLocked(workDir, QueueClaimData{
				NodeID:    nodeID,
				TargetID:  targetID,
				Message:   msg,
				ClaimedAt: time.Now().Unix(),
			})
		}
		s.queueMu.Unlock()
		s.broadcastQueueChanged(workDir)
		return
	}
	if len(targets) == 1 && targets[0] == nodeID {
		return
	}
	for _, targetID := range targets {
		if s.activity.status(workDir, targetID) == HarnessStatusActive {
			continue
		}
		mgr.WriteInput(targetID, msg+"\r")
		s.queueMu.Lock()
		if s.queuedMessages[workDir][nodeID] == msg {
			delete(s.queuedMessages[workDir], nodeID)
			s.appendQueueClaimLocked(workDir, QueueClaimData{
				NodeID:    nodeID,
				TargetID:  targetID,
				Message:   msg,
				ClaimedAt: time.Now().Unix(),
			})
		}
		s.queueMu.Unlock()
		s.broadcastQueueChanged(workDir)
		return
	}
}

func (s *Server) queueTargetsLocked(workDir string, nodeID model.NodeID) []model.NodeID {
	tree := s.queueTrees[workDir]
	if tree == nil {
		return []model.NodeID{nodeID}
	}
	targets := tree.QueueTargets(nodeID)
	if len(targets) == 0 {
		return nil
	}
	return targets
}

func (s *Server) appendQueueClaimLocked(workDir string, claim QueueClaimData) {
	s.ensureQueueMaps()
	claims := append(s.queueClaims[workDir], claim)
	if len(claims) > 100 {
		claims = claims[len(claims)-100:]
	}
	s.queueClaims[workDir] = claims
}

func (s *Server) queueClaimsSnapshot(workDir string) []QueueClaimData {
	workDir = s.normalizeWorkDir(workDir)
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	s.ensureQueueMaps()
	claims := s.queueClaims[workDir]
	out := make([]QueueClaimData, len(claims))
	copy(out, claims)
	return out
}

func (s *Server) broadcastQueueChanged(workDir string) {
	s.broadcastEvent(Event{
		Type: EventQueueChanged,
		Data: mustMarshal(QueueChangedData{WorkDir: workDir, Messages: s.queuedMessagesSnapshot(workDir), Claims: s.queueClaimsSnapshot(workDir)}),
	})
}

func (s *Server) notify(p NotificationParams) {
	workDir := s.normalizeWorkDir(p.WorkDir)
	cfg := s.currentConfig()
	if !shouldSendNotification(cfg, p.Kind) {
		return
	}
	cooldown := time.Duration(cfg.Notifications.CooldownSeconds) * time.Second
	if !s.notifications.ready(workDir, p.NodeID, cooldown) {
		return
	}
	sendDesktopNotification(cfg.Notifications.Command, p.Title, p.Body)
}

func (s *Server) updateHarnessStatusForOutput(workDir string, nodeID model.NodeID, text string) string {
	workDir = s.normalizeWorkDir(workDir)
	if pattern := s.currentConfig().General.QueuePromptPattern; pattern != "" && strings.Contains(text, pattern) {
		s.setHarnessStatus(workDir, nodeID, HarnessStatusIdle)
		return HarnessStatusIdle
	}
	if !s.activity.outputActive(workDir, nodeID, text) {
		return s.activity.status(workDir, nodeID)
	}
	_, version := s.setHarnessStatus(workDir, nodeID, HarnessStatusActive)
	go func() {
		time.Sleep(daemonActiveDuration)
		if s.activity.version(workDir, nodeID) == version {
			s.setHarnessStatus(workDir, nodeID, HarnessStatusIdle)
			s.tryDeliverQueuedMessages(workDir)
		}
	}()
	return HarnessStatusActive
}

func (s *Server) setHarnessStatus(workDir string, nodeID model.NodeID, status string) (changed bool, version int64) {
	workDir = s.normalizeWorkDir(workDir)
	changed, version = s.activity.setStatus(workDir, nodeID, status)
	if changed {
		s.broadcastEvent(Event{
			Type: EventSessionStatus,
			Data: mustMarshal(SessionStatusData{WorkDir: workDir, NodeID: nodeID, Status: status}),
		})
	}
	return changed, version
}

func (s *Server) sessionStatuses(workDir string) map[model.NodeID]string {
	workDir = s.normalizeWorkDir(workDir)
	statuses := s.activity.statusesFor(workDir)
	if mgr := s.managerIfExists(workDir); mgr != nil {
		for _, nodeID := range mgr.RunningIDs() {
			if statuses[nodeID] == "" || statuses[nodeID] == HarnessStatusStopped {
				statuses[nodeID] = HarnessStatusIdle
			}
		}
	}
	if statuses == nil {
		statuses = make(map[model.NodeID]string)
	}
	return statuses
}

func mustMarshal(v any) json.RawMessage {
	data, _ := json.Marshal(v)
	return data
}
