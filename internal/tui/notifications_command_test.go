package tui

import (
	"context"
	"reflect"
	"testing"
)

func TestSendDesktopNotificationCustomCommand(t *testing.T) {
	var gotName string
	var gotArgs []string
	oldRunner := runNotificationCommand
	runNotificationCommand = func(ctx context.Context, name string, args ...string) error {
		gotName = name
		gotArgs = append([]string(nil), args...)
		return nil
	}
	t.Cleanup(func() { runNotificationCommand = oldRunner })

	sendDesktopNotification("am-notify --urgency low", "Title", "Body")

	if gotName != "am-notify" {
		t.Fatalf("expected command am-notify, got %q", gotName)
	}
	wantArgs := []string{"--urgency", "low", "Title", "Body"}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("expected args %v, got %v", wantArgs, gotArgs)
	}
}

func TestAppleScriptQuoteEscapesDoubleQuotes(t *testing.T) {
	got := appleScriptQuote(`hello "world" \ path`)
	want := `"hello \"world\" \\ path"`
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
