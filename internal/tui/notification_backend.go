package tui

import "github.com/gngeorgiev/am/internal/model"

type notificationBackend interface {
	Notify(nodeID model.NodeID, kind, title, body string) error
}
