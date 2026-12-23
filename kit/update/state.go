package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

type State struct {
	Current            string    `json:"current"`
	Previous           string    `json:"previous,omitempty"`
	SHA256             string    `json:"sha256,omitempty"`
	PreviousSHA256     string    `json:"previousSha256,omitempty"`
	UpdatedAt          time.Time `json:"updatedAt"`
	ReleaseURL         string    `json:"releaseUrl,omitempty"`
	PreviousReleaseURL string    `json:"previousReleaseUrl,omitempty"`
	Drifted            bool      `json:"-"`
}

func statePath(target Target) string {
	return target.Path + ".update.json"
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sha256Hex(data), nil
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
	if state.SHA256 != "" {
		actual, err := fileSHA256(target.Path)
		state.Drifted = err != nil || actual != state.SHA256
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
