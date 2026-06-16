package tui

import "github.com/gngeorgiev/am/internal/model"

type sessionStatusBackend interface {
	SessionStatuses() (map[model.NodeID]string, error)
}
