package daemon

import (
	"encoding/json"
	"sync"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
)

// RemoteManager implements pty.SessionManager by proxying to the daemon.
type RemoteManager struct {
	client      *Client
	workDir     string
	reconnectFn func(workDir string) (*Client, error)
	eventCh     chan Event
	eventsOnce  sync.Once
}

var _ pty.SessionManager = (*RemoteManager)(nil)

// NewRemoteManager creates a remote manager connected to the daemon.
func NewRemoteManager(client *Client, workDir string) *RemoteManager {
	return &RemoteManager{client: client, workDir: workDir, reconnectFn: EnsureDaemon}
}

// reconnect attempts to reconnect to the daemon, starting it if needed.
func (rm *RemoteManager) reconnect() error {
	client, err := rm.reconnectFn(rm.workDir)
	if err != nil {
		return err
	}
	rm.client = client
	return nil
}

// call wraps client.Call with one reconnection attempt on failure.
func (rm *RemoteManager) call(method string, params any) (json.RawMessage, error) {
	data, err := rm.client.Call(method, params)
	if err == nil {
		return data, nil
	}
	// Try reconnecting once.
	if reconnErr := rm.reconnect(); reconnErr != nil {
		return nil, err // return original error
	}
	return rm.client.Call(method, params)
}

// Events returns the daemon event channel for title changes, session exits, etc.
func (rm *RemoteManager) Events() <-chan Event {
	rm.eventsOnce.Do(func() {
		rm.eventCh = make(chan Event, 64)
		go rm.forwardEvents()
	})
	return rm.eventCh
}

// GetConfig fetches the daemon-owned computed configuration.
func (rm *RemoteManager) GetConfig() (*config.Config, error) {
	data, err := rm.call(MethodGetConfig, nil)
	if err != nil {
		return nil, err
	}
	var result ConfigData
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	if result.Config == nil {
		return config.DefaultConfig(), nil
	}
	return result.Config, nil
}

func (rm *RemoteManager) forwardEvents() {
	defer close(rm.eventCh)
	for evt := range rm.client.Events() {
		if !eventMatchesWorkDir(evt, rm.workDir) {
			continue
		}
		select {
		case rm.eventCh <- evt:
		default:
		}
	}
}

func eventMatchesWorkDir(evt Event, workDir string) bool {
	switch evt.Type {
	case EventTitleChanged:
		var d TitleChangedData
		if json.Unmarshal(evt.Data, &d) != nil {
			return false
		}
		return d.WorkDir == "" || d.WorkDir == workDir
	case EventSessionOutput:
		var d SessionOutputData
		if json.Unmarshal(evt.Data, &d) != nil {
			return false
		}
		return d.WorkDir == "" || d.WorkDir == workDir
	case EventSessionExited, EventSessionInvalid:
		var d SessionExitedData
		if json.Unmarshal(evt.Data, &d) != nil {
			return false
		}
		return d.WorkDir == "" || d.WorkDir == workDir
	case EventSessionStatus:
		var d SessionStatusData
		if json.Unmarshal(evt.Data, &d) != nil {
			return false
		}
		return d.WorkDir == "" || d.WorkDir == workDir
	case EventQueueChanged:
		var d QueueChangedData
		if json.Unmarshal(evt.Data, &d) != nil {
			return false
		}
		return d.WorkDir == "" || d.WorkDir == workDir
	default:
		return true
	}
}

func (rm *RemoteManager) Launch(nodeID model.NodeID, width, height int, command string, args []string, workDir string, opts *pty.LaunchOptions) error {
	var env []string
	if opts != nil {
		env = opts.Env
	}
	// LaunchOptions callbacks are handled daemon-side via events, so we ignore opts.
	_, err := rm.call(MethodLaunch, LaunchParams{
		NodeID:     nodeID,
		Width:      width,
		Height:     height,
		Command:    command,
		Args:       args,
		WorkDir:    rm.workDir,
		ProcessDir: workDir,
		Env:        env,
	})
	return err
}

func (rm *RemoteManager) WriteInput(nodeID model.NodeID, input string) {
	rm.call(MethodWriteInput, WriteInputParams{WorkDir: rm.workDir, NodeID: nodeID, Input: input})
}

func (rm *RemoteManager) QueuedMessages() (map[model.NodeID]string, error) {
	data, err := rm.call(MethodQueuedMessages, ProjectParam{WorkDir: rm.workDir})
	if err != nil {
		return nil, err
	}
	var result QueuedMessagesData
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	if result.Messages == nil {
		result.Messages = make(map[model.NodeID]string)
	}
	return result.Messages, nil
}

func (rm *RemoteManager) SetQueuedMessage(nodeID model.NodeID, message string) error {
	_, err := rm.call(MethodQueueMessage, QueueMessageParams{WorkDir: rm.workDir, NodeID: nodeID, Message: message})
	return err
}

func (rm *RemoteManager) SetQueuedMessageWithTree(nodeID model.NodeID, message string, tree *model.Tree) error {
	_, err := rm.call(MethodQueueMessage, QueueMessageParams{WorkDir: rm.workDir, NodeID: nodeID, Message: message, Tree: tree})
	return err
}

func (rm *RemoteManager) SetQueuePaused(paused bool) error {
	_, err := rm.call(MethodQueuePause, QueuePauseParams{WorkDir: rm.workDir, Paused: paused})
	return err
}

func (rm *RemoteManager) SetQueueTree(tree *model.Tree) error {
	_, err := rm.call(MethodQueueTree, QueueTreeParams{WorkDir: rm.workDir, Tree: tree})
	return err
}

func (rm *RemoteManager) Notify(nodeID model.NodeID, kind, title, body string) error {
	_, err := rm.call(MethodNotify, NotificationParams{
		WorkDir: rm.workDir,
		NodeID:  nodeID,
		Kind:    kind,
		Title:   title,
		Body:    body,
	})
	return err
}

func (rm *RemoteManager) GetCachedContent(nodeID model.NodeID) (string, bool) {
	data, err := rm.call(MethodGetCached, NodeIDParam{WorkDir: rm.workDir, NodeID: nodeID})
	if err != nil {
		return "", false
	}
	var result CachedContentData
	json.Unmarshal(data, &result)
	return result.Content, result.Found
}

func (rm *RemoteManager) ResizePTY(nodeID model.NodeID, width, height int) {
	rm.call(MethodResize, ResizeParams{WorkDir: rm.workDir, NodeID: nodeID, Width: width, Height: height})
}

func (rm *RemoteManager) CursorPosition(nodeID model.NodeID) (int, int, bool) {
	data, err := rm.call(MethodCursorPosition, NodeIDParam{WorkDir: rm.workDir, NodeID: nodeID})
	if err != nil {
		return 0, 0, false
	}
	var result CursorPositionData
	json.Unmarshal(data, &result)
	return result.X, result.Y, result.OK
}

func (rm *RemoteManager) ScrollbackLen(nodeID model.NodeID) int {
	data, err := rm.call(MethodScrollbackLen, NodeIDParam{WorkDir: rm.workDir, NodeID: nodeID})
	if err != nil {
		return 0
	}
	var result IntData
	json.Unmarshal(data, &result)
	return result.Value
}

func (rm *RemoteManager) RenderScrollback(nodeID model.NodeID, offset, height int) (string, bool) {
	data, err := rm.call(MethodRenderScrollback, ScrollbackParams{WorkDir: rm.workDir, NodeID: nodeID, Offset: offset, Height: height})
	if err != nil {
		return "", false
	}
	var result CachedContentData
	json.Unmarshal(data, &result)
	return result.Content, result.Found
}

func (rm *RemoteManager) RenderWithSelection(nodeID model.NodeID, scrollOffset, height, startRow, startCol, endRow, endCol int) (string, bool) {
	data, err := rm.call(MethodRenderWithSelection, SelectionParams{
		WorkDir: rm.workDir, NodeID: nodeID, Offset: scrollOffset, Height: height,
		StartRow: startRow, StartCol: startCol, EndRow: endRow, EndCol: endCol,
	})
	if err != nil {
		return "", false
	}
	var result CachedContentData
	json.Unmarshal(data, &result)
	return result.Content, result.Found
}

func (rm *RemoteManager) ExtractText(nodeID model.NodeID, scrollOffset, height, startRow, startCol, endRow, endCol int) string {
	data, err := rm.call(MethodExtractText, SelectionParams{
		WorkDir: rm.workDir, NodeID: nodeID, Offset: scrollOffset, Height: height,
		StartRow: startRow, StartCol: startCol, EndRow: endRow, EndCol: endCol,
	})
	if err != nil {
		return ""
	}
	var result TextData
	json.Unmarshal(data, &result)
	return result.Text
}

func (rm *RemoteManager) IsRunning(nodeID model.NodeID) bool {
	data, err := rm.call(MethodIsRunning, NodeIDParam{WorkDir: rm.workDir, NodeID: nodeID})
	if err != nil {
		return false
	}
	var result BoolData
	json.Unmarshal(data, &result)
	return result.Result
}

func (rm *RemoteManager) HasEverRun(nodeID model.NodeID) bool {
	data, err := rm.call(MethodHasEverRun, NodeIDParam{WorkDir: rm.workDir, NodeID: nodeID})
	if err != nil {
		return false
	}
	var result BoolData
	json.Unmarshal(data, &result)
	return result.Result
}

func (rm *RemoteManager) RunningIDs() []model.NodeID {
	data, err := rm.call(MethodRunningIDs, ProjectParam{WorkDir: rm.workDir})
	if err != nil {
		return nil
	}
	var result RunningIDsData
	json.Unmarshal(data, &result)
	return result.IDs
}

func (rm *RemoteManager) SessionStatuses() (map[model.NodeID]string, error) {
	data, err := rm.call(MethodSessionStatuses, ProjectParam{WorkDir: rm.workDir})
	if err != nil {
		return nil, err
	}
	var result SessionStatusesData
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	if result.Statuses == nil {
		result.Statuses = make(map[model.NodeID]string)
	}
	return result.Statuses, nil
}

func (rm *RemoteManager) Close(nodeID model.NodeID) error {
	_, err := rm.call(MethodClose, NodeIDParam{WorkDir: rm.workDir, NodeID: nodeID})
	return err
}

func (rm *RemoteManager) CloseAll() {
	rm.call(MethodCloseAll, ProjectParam{WorkDir: rm.workDir})
}

// Disconnect closes the client connection without killing sessions.
func (rm *RemoteManager) Disconnect() {
	rm.client.Close()
}
