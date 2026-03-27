package daemon

import (
	"bufio"
	"bytes"
	"encoding/json"
	"testing"
)

func TestWriteAndReadJSON(t *testing.T) {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)

	msg := Request{ID: "1", Method: MethodPing}
	if err := writeJSON(w, msg); err != nil {
		t.Fatalf("writeJSON: %v", err)
	}

	r := bufio.NewReader(&buf)
	line, err := readJSON(r)
	if err != nil {
		t.Fatalf("readJSON: %v", err)
	}

	var got Request
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.ID != "1" || got.Method != MethodPing {
		t.Fatalf("expected id=1 method=ping, got id=%q method=%q", got.ID, got.Method)
	}
}

func TestResponseDistinguishedFromEvent(t *testing.T) {
	resp := Response{ID: "42", Data: json.RawMessage(`{"result":true}`)}
	evt := Event{Type: EventTitleChanged, Data: json.RawMessage(`{"node_id":"abc"}`)}

	respBytes, _ := json.Marshal(resp)
	evtBytes, _ := json.Marshal(evt)

	// Response has "id" field
	var respMap map[string]json.RawMessage
	json.Unmarshal(respBytes, &respMap)
	if _, ok := respMap["id"]; !ok {
		t.Fatal("response should have 'id' field")
	}

	// Event has "type" field but no "id"
	var evtMap map[string]json.RawMessage
	json.Unmarshal(evtBytes, &evtMap)
	if _, ok := evtMap["type"]; !ok {
		t.Fatal("event should have 'type' field")
	}
	if _, ok := evtMap["id"]; ok {
		t.Fatal("event should not have 'id' field")
	}
}

func TestLaunchParamsSerialization(t *testing.T) {
	p := LaunchParams{
		NodeID:  "node1",
		Width:   120,
		Height:  40,
		Command: "claude",
		Args:    []string{"--session-id", "abc"},
		WorkDir: "/tmp",
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got LaunchParams
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.NodeID != "node1" {
		t.Errorf("expected node_id=node1, got %q", got.NodeID)
	}
	if got.Command != "claude" {
		t.Errorf("expected command=claude, got %q", got.Command)
	}
	if len(got.Args) != 2 || got.Args[0] != "--session-id" {
		t.Errorf("unexpected args: %v", got.Args)
	}
}
