package tui

import (
	"errors"
	"reflect"
	"testing"
)

func TestSelectClipboardCommand(t *testing.T) {
	tests := []struct {
		name     string
		goos     string
		env      map[string]string
		commands map[string]bool
		want     clipboardCommand
		wantOK   bool
	}{
		{
			name:     "macOS uses pbcopy",
			goos:     "darwin",
			commands: map[string]bool{"pbcopy": true},
			want:     clipboardCommand{name: "pbcopy"},
			wantOK:   true,
		},
		{
			name:     "Linux Wayland uses wl-copy",
			goos:     "linux",
			env:      map[string]string{"WAYLAND_DISPLAY": "wayland-1", "DISPLAY": ":1"},
			commands: map[string]bool{"wl-copy": true, "xclip": true},
			want:     clipboardCommand{name: "wl-copy"},
			wantOK:   true,
		},
		{
			name:     "Linux X11 uses xclip",
			goos:     "linux",
			env:      map[string]string{"DISPLAY": ":0"},
			commands: map[string]bool{"xclip": true, "xsel": true},
			want:     clipboardCommand{name: "xclip", args: []string{"-selection", "clipboard"}},
			wantOK:   true,
		},
		{
			name:     "Linux X11 falls back to xsel",
			goos:     "linux",
			env:      map[string]string{"DISPLAY": ":0"},
			commands: map[string]bool{"xsel": true},
			want:     clipboardCommand{name: "xsel", args: []string{"--clipboard", "--input"}},
			wantOK:   true,
		},
		{
			name:     "Linux without clipboard tool returns false",
			goos:     "linux",
			env:      map[string]string{"DISPLAY": ":0"},
			commands: map[string]bool{},
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string {
				return tt.env[key]
			}
			lookPath := func(name string) (string, error) {
				if tt.commands[name] {
					return "/usr/bin/" + name, nil
				}
				return "", errors.New("not found")
			}

			got, ok := selectClipboardCommand(tt.goos, getenv, lookPath)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("command = %#v, want %#v", got, tt.want)
			}
		})
	}
}
