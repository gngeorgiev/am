package daemon

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/state"
)

var configWatchInterval = time.Second

func (s *Server) initConfig() {
	path, err := state.ConfigFilePath()
	if err != nil {
		s.cfgMu.Lock()
		s.cfg = config.DefaultConfig()
		s.cfgMu.Unlock()
		return
	}
	s.configPath = path
	cfg, err := config.LoadFrom(path)
	if err != nil {
		log.Printf("load config: %v", err)
		cfg = config.DefaultConfig()
	}
	s.cfgMu.Lock()
	s.cfg = cfg
	s.cfgMu.Unlock()
	s.recordConfigFileState()
}

func (s *Server) currentConfig() *config.Config {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil {
		return config.DefaultConfig()
	}
	return s.cfg
}

func (s *Server) configWatcher(ctxDone <-chan struct{}) {
	ticker := time.NewTicker(configWatchInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctxDone:
			return
		case <-ticker.C:
			s.reloadConfigIfChanged()
		}
	}
}

func (s *Server) reloadConfigIfChanged() {
	if s.configPath == "" {
		return
	}
	changed, exists, modTime, size := s.configFileChanged()
	if !changed {
		return
	}

	cfg, err := config.LoadFrom(s.configPath)
	if err != nil {
		log.Printf("reload config: %v", err)
		s.cfgMu.Lock()
		s.configExists = exists
		s.configModTime = modTime
		s.configSize = size
		s.cfgMu.Unlock()
		return
	}

	s.cfgMu.Lock()
	s.cfg = cfg
	s.configExists = exists
	s.configModTime = modTime
	s.configSize = size
	s.cfgMu.Unlock()

	s.broadcastEvent(Event{
		Type: EventConfigChanged,
		Data: mustMarshal(ConfigChangedData{Config: cfg}),
	})
}

func (s *Server) recordConfigFileState() {
	if s.configPath == "" {
		return
	}
	info, err := os.Stat(s.configPath)
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	if err != nil {
		s.configExists = false
		s.configModTime = time.Time{}
		s.configSize = 0
		return
	}
	s.configExists = true
	s.configModTime = info.ModTime()
	s.configSize = info.Size()
}

func (s *Server) configFileChanged() (changed bool, exists bool, modTime time.Time, size int64) {
	info, err := os.Stat(s.configPath)
	s.cfgMu.RLock()
	prevExists := s.configExists
	prevModTime := s.configModTime
	prevSize := s.configSize
	s.cfgMu.RUnlock()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return prevExists, false, time.Time{}, 0
		}
		return false, prevExists, prevModTime, prevSize
	}
	exists = true
	modTime = info.ModTime()
	size = info.Size()
	changed = !prevExists || !modTime.Equal(prevModTime) || size != prevSize
	return changed, exists, modTime, size
}
