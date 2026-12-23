package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

type State struct {
	Current    string    `json:"current"`
	Previous   string    `json:"previous,omitempty"`
	UpdatedAt  time.Time `json:"updatedAt"`
	ReleaseURL string    `json:"releaseUrl,omitempty"`
}

func statePath(target Target) string {
	return target.Path + ".update.json"
}

func (i *FileInstaller) ReadState(target Target) (State, error) {
	data, err := os.ReadFile(statePath(target))
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read update state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("read update state: %w", err)
	}
	return state, nil
}

func (i *FileInstaller) WriteState(target Target, state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(statePath(target), append(data, '\n'), 0o644)
}
