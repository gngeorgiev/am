package daemon

import (
	"encoding/json"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
)

// RemoteManager implements pty.SessionManager by proxying to the daemon.
type RemoteManager struct {
	client      *Client
	workDir     string
	reconnectFn func(workDir string) (*Client, error)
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
	return rm.client.Events()
}

func (rm *RemoteManager) Launch(nodeID model.NodeID, width, height int, command string, args []string, workDir string, opts *pty.LaunchOptions) error {
	var env []string
	if opts != nil {
		env = opts.Env
	}
	// LaunchOptions callbacks are handled daemon-side via events, so we ignore opts.
	_, err := rm.call(MethodLaunch, LaunchParams{
		NodeID:  nodeID,
		Width:   width,
		Height:  height,
		Command: command,
		Args:    args,
		WorkDir: workDir,
		Env:     env,
	})
	return err
}

func (rm *RemoteManager) WriteInput(nodeID model.NodeID, input string) {
	rm.call(MethodWriteInput, WriteInputParams{NodeID: nodeID, Input: input})
}

func (rm *RemoteManager) GetCachedContent(nodeID model.NodeID) (string, bool) {
	data, err := rm.call(MethodGetCached, NodeIDParam{NodeID: nodeID})
	if err != nil {
		return "", false
	}
	var result CachedContentData
	json.Unmarshal(data, &result)
	return result.Content, result.Found
}

func (rm *RemoteManager) ResizePTY(nodeID model.NodeID, width, height int) {
	rm.call(MethodResize, ResizeParams{NodeID: nodeID, Width: width, Height: height})
}

func (rm *RemoteManager) CursorPosition(nodeID model.NodeID) (int, int, bool) {
	data, err := rm.call(MethodCursorPosition, NodeIDParam{NodeID: nodeID})
	if err != nil {
		return 0, 0, false
	}
	var result CursorPositionData
	json.Unmarshal(data, &result)
	return result.X, result.Y, result.OK
}

func (rm *RemoteManager) ScrollbackLen(nodeID model.NodeID) int {
	data, err := rm.call(MethodScrollbackLen, NodeIDParam{NodeID: nodeID})
	if err != nil {
		return 0
	}
	var result IntData
	json.Unmarshal(data, &result)
	return result.Value
}

func (rm *RemoteManager) RenderScrollback(nodeID model.NodeID, offset, height int) (string, bool) {
	data, err := rm.call(MethodRenderScrollback, ScrollbackParams{NodeID: nodeID, Offset: offset, Height: height})
	if err != nil {
		return "", false
	}
	var result CachedContentData
	json.Unmarshal(data, &result)
	return result.Content, result.Found
}

func (rm *RemoteManager) RenderWithSelection(nodeID model.NodeID, scrollOffset, height, startRow, startCol, endRow, endCol int) (string, bool) {
	data, err := rm.call(MethodRenderWithSelection, SelectionParams{
		NodeID: nodeID, Offset: scrollOffset, Height: height,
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
		NodeID: nodeID, Offset: scrollOffset, Height: height,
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
	data, err := rm.call(MethodIsRunning, NodeIDParam{NodeID: nodeID})
	if err != nil {
		return false
	}
	var result BoolData
	json.Unmarshal(data, &result)
	return result.Result
}

func (rm *RemoteManager) HasEverRun(nodeID model.NodeID) bool {
	data, err := rm.call(MethodHasEverRun, NodeIDParam{NodeID: nodeID})
	if err != nil {
		return false
	}
	var result BoolData
	json.Unmarshal(data, &result)
	return result.Result
}

func (rm *RemoteManager) RunningIDs() []model.NodeID {
	data, err := rm.call(MethodRunningIDs, nil)
	if err != nil {
		return nil
	}
	var result RunningIDsData
	json.Unmarshal(data, &result)
	return result.IDs
}

func (rm *RemoteManager) Close(nodeID model.NodeID) error {
	_, err := rm.call(MethodClose, NodeIDParam{NodeID: nodeID})
	return err
}

func (rm *RemoteManager) CloseAll() {
	rm.call(MethodCloseAll, nil)
}

// Disconnect closes the client connection without killing sessions.
func (rm *RemoteManager) Disconnect() {
	rm.client.Close()
}
