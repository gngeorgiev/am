package daemon

import (
	"bufio"
	"encoding/json"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

// Method constants for RPC.
const (
	MethodLaunch              = "launch"
	MethodWriteInput          = "write_input"
	MethodResize              = "resize"
	MethodGetCached           = "get_cached_content"
	MethodIsRunning           = "is_running"
	MethodHasEverRun          = "has_ever_run"
	MethodRunningIDs          = "running_ids"
	MethodSessionStatuses     = "session_statuses"
	MethodClose               = "close"
	MethodCloseAll            = "close_all"
	MethodScrollbackLen       = "scrollback_len"
	MethodRenderScrollback    = "render_scrollback"
	MethodRenderWithSelection = "render_with_selection"
	MethodExtractText         = "extract_text"
	MethodCursorPosition      = "cursor_position"
	MethodSubscribe           = "subscribe"
	MethodPing                = "ping"
	MethodGetCommit           = "get_commit"
	MethodGetConfig           = "get_config"
	MethodQueueMessage        = "queue_message"
	MethodQueuedMessages      = "queued_messages"
	MethodQueuePause          = "queue_pause"
	MethodQueueTree           = "queue_tree"
	MethodNotify              = "notify"
	MethodShutdown            = "shutdown"
)

// Event type constants.
const (
	EventTitleChanged   = "title_changed"
	EventSessionOutput  = "session_output"
	EventSessionExited  = "session_exited"
	EventSessionInvalid = "session_invalid"
	EventSessionStatus  = "session_status"
	EventConfigChanged  = "config_changed"
	EventQueueChanged   = "queue_changed"
)

// Request is a client-to-daemon RPC request.
type Request struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response is a daemon-to-client RPC response.
type Response struct {
	ID    string          `json:"id,omitempty"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// Event is a daemon-pushed notification (no request ID).
type Event struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// --- Param types ---

type ProjectParam struct {
	WorkDir string `json:"work_dir"`
}

type LaunchParams struct {
	NodeID     model.NodeID `json:"node_id"`
	Width      int          `json:"width"`
	Height     int          `json:"height"`
	Command    string       `json:"command"`
	Args       []string     `json:"args"`
	WorkDir    string       `json:"work_dir"`
	ProcessDir string       `json:"process_dir,omitempty"`
	Env        []string     `json:"env,omitempty"`
}

type NodeIDParam struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
}

type WriteInputParams struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
	Input   string       `json:"input"`
}

type QueueMessageParams struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
	Message string       `json:"message"`
	Tree    *model.Tree  `json:"tree,omitempty"`
}

type QueuePauseParams struct {
	WorkDir string `json:"work_dir"`
	Paused  bool   `json:"paused"`
}

type QueueTreeParams struct {
	WorkDir string      `json:"work_dir"`
	Tree    *model.Tree `json:"tree"`
}

type NotificationParams struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
	Kind    string       `json:"kind"`
	Title   string       `json:"title"`
	Body    string       `json:"body"`
}

type ResizeParams struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
	Width   int          `json:"width"`
	Height  int          `json:"height"`
}

type ScrollbackParams struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
	Offset  int          `json:"offset"`
	Height  int          `json:"height"`
}

type SelectionParams struct {
	WorkDir  string       `json:"work_dir"`
	NodeID   model.NodeID `json:"node_id"`
	Offset   int          `json:"offset"`
	Height   int          `json:"height"`
	StartRow int          `json:"start_row"`
	StartCol int          `json:"start_col"`
	EndRow   int          `json:"end_row"`
	EndCol   int          `json:"end_col"`
}

type IntData struct {
	Value int `json:"value"`
}

type TextData struct {
	Text string `json:"text"`
}

type ConfigData struct {
	Config *config.Config `json:"config"`
}

type QueuedMessagesData struct {
	Messages map[model.NodeID]string `json:"messages"`
	Claims   []QueueClaimData        `json:"claims,omitempty"`
}

// --- Response data types ---

type CachedContentData struct {
	Content string `json:"content"`
	Found   bool   `json:"found"`
}

type BoolData struct {
	Result bool `json:"result"`
}

type RunningIDsData struct {
	IDs []model.NodeID `json:"ids"`
}

type SessionStatusesData struct {
	Statuses map[model.NodeID]string `json:"statuses"`
}

type CursorPositionData struct {
	X  int  `json:"x"`
	Y  int  `json:"y"`
	OK bool `json:"ok"`
}

// --- Event data types ---

type TitleChangedData struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
	Title   string       `json:"title"`
}

type SessionExitedData struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
}

type SessionOutputData struct {
	WorkDir       string       `json:"work_dir"`
	NodeID        model.NodeID `json:"node_id"`
	Text          string       `json:"text"`
	EventKind     string       `json:"event_kind,omitempty"`
	EventText     string       `json:"event_text,omitempty"`
	HarnessStatus string       `json:"harness_status,omitempty"`
	HarnessActive bool         `json:"harness_active,omitempty"`
}

type SessionStatusData struct {
	WorkDir string       `json:"work_dir"`
	NodeID  model.NodeID `json:"node_id"`
	Status  string       `json:"status"`
}

type ConfigChangedData struct {
	Config *config.Config `json:"config"`
}

type QueueChangedData struct {
	WorkDir  string                  `json:"work_dir"`
	Messages map[model.NodeID]string `json:"messages"`
	Claims   []QueueClaimData        `json:"claims,omitempty"`
}

type QueueClaimData struct {
	NodeID    model.NodeID `json:"node_id"`
	TargetID  model.NodeID `json:"target_id"`
	Message   string       `json:"message"`
	ClaimedAt int64        `json:"claimed_at"`
}

// writeJSON writes a JSON-line message to a buffered writer.
func writeJSON(w *bufio.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = w.Write(data)
	if err != nil {
		return err
	}
	return w.Flush()
}

// readJSON reads a JSON-line message from a buffered reader.
func readJSON(r *bufio.Reader) ([]byte, error) {
	return r.ReadBytes('\n')
}
