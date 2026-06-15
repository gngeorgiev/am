package tui

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"runtime"
)

type clipboardCommand struct {
	name string
	args []string
}

func copyToClipboard(text string) error {
	cmdSpec, ok := selectClipboardCommand(runtime.GOOS, os.Getenv, exec.LookPath)
	if !ok {
		return errors.New("no clipboard command found")
	}

	cmd := exec.Command(cmdSpec.name, cmdSpec.args...)
	cmd.Stdin = bytes.NewReader([]byte(text))
	return cmd.Run()
}

func selectClipboardCommand(goos string, getenv func(string) string, lookPath func(string) (string, error)) (clipboardCommand, bool) {
	exists := func(name string) bool {
		_, err := lookPath(name)
		return err == nil
	}

	switch goos {
	case "darwin":
		if exists("pbcopy") {
			return clipboardCommand{name: "pbcopy"}, true
		}
	case "linux":
		if getenv("WAYLAND_DISPLAY") != "" && exists("wl-copy") {
			return clipboardCommand{name: "wl-copy"}, true
		}
		if getenv("DISPLAY") != "" {
			if exists("xclip") {
				return clipboardCommand{name: "xclip", args: []string{"-selection", "clipboard"}}, true
			}
			if exists("xsel") {
				return clipboardCommand{name: "xsel", args: []string{"--clipboard", "--input"}}, true
			}
		}
		if getenv("WSL_DISTRO_NAME") != "" && exists("clip.exe") {
			return clipboardCommand{name: "clip.exe"}, true
		}
		if exists("termux-clipboard-set") {
			return clipboardCommand{name: "termux-clipboard-set"}, true
		}
	}

	if exists("pbcopy") {
		return clipboardCommand{name: "pbcopy"}, true
	}
	return clipboardCommand{}, false
}
