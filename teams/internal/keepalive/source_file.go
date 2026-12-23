package keepalive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type cachedOverride struct {
	known  bool
	mod    time.Time
	size   int64
	stored override
	exists bool
	reason string
}

func (s *Source) overridePath() string {
	return filepath.Join(s.Store.dir, overrideFile)
}

func (s *Source) load() cachedOverride {
	info, err := os.Stat(s.overridePath())
	if err != nil {
		s.cache = cachedOverride{known: true}
		return s.cache
	}
	if s.cache.known && s.cache.exists && s.cache.mod.Equal(info.ModTime()) && s.cache.size == info.Size() {
		return s.cache
	}
	s.reads++
	s.cache = parseOverride(s.overridePath())
	s.cache.mod, s.cache.size = info.ModTime(), info.Size()
	return s.cache
}

func parseOverride(path string) cachedOverride {
	loaded := cachedOverride{known: true, exists: true}
	data, err := os.ReadFile(path)
	if err != nil {
		return cachedOverride{known: true}
	}
	if err := json.Unmarshal(data, &loaded.stored); err != nil {
		loaded.reason = "it is not valid JSON"
		return loaded
	}
	if _, err := loaded.stored.Schedule(); err != nil {
		loaded.reason = err.Error()
	}
	return loaded
}

func (s *Source) write(stored override) error {
	if err := os.MkdirAll(s.Store.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(s.Store.dir, overrideFile+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), s.overridePath()); err != nil {
		return err
	}
	s.cache = cachedOverride{}
	return nil
}
