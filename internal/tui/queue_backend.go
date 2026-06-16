package tui

import "github.com/gngeorgiev/am/internal/model"

type queueBackend interface {
	QueuedMessages() (map[model.NodeID]string, error)
	SetQueuedMessage(model.NodeID, string) error
	SetQueuePaused(bool) error
	SetQueueTree(*model.Tree) error
}

type queueTreeMessageBackend interface {
	SetQueuedMessageWithTree(model.NodeID, string, *model.Tree) error
}
