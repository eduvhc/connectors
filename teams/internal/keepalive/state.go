package keepalive

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	stateFile  = "presence-state.json"
	eventsFile = "presence-events.jsonl"
)

type AuthFailure struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
}

type State struct {
	EndpointID    string       `json:"endpointId"`
	StartedDay    string       `json:"startedDay,omitempty"`
	AppearAway    string       `json:"appearAway,omitempty"`
	OutOfOffice   bool         `json:"outOfOffice,omitempty"`
	Category      string       `json:"category,omitempty"`
	CategorySince int64        `json:"categorySince,omitempty"`
	Availability  string       `json:"availability,omitempty"`
	Activity      string       `json:"activity,omitempty"`
	Failures      int          `json:"failures,omitempty"`
	LastError     string       `json:"lastError,omitempty"`
	LastSuccess   int64        `json:"lastSuccess,omitempty"`
	Auth          *AuthFailure `json:"auth,omitempty"`
}

type Store struct {
	dir string
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Load() State {
	var state State
	if data, err := os.ReadFile(filepath.Join(s.dir, stateFile)); err == nil {
		_ = json.Unmarshal(data, &state)
	}
	if state.EndpointID == "" {
		state.EndpointID = newEndpointID()
	}
	return state
}

func (s *Store) Save(state State) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(s.dir, stateFile+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(s.dir, stateFile))
}

func (s *Store) EventsPath() string {
	return filepath.Join(s.dir, eventsFile)
}

func newEndpointID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("tms-%d", time.Now().UnixNano())
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
