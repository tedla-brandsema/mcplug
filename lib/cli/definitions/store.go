package definitions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/tedla-brandsema/mcplug/lib/core/privatefile"
)

var (
	ErrNotFound = errors.New("tool does not exist")
	ErrExists   = errors.New("a tool with this name already exists")
)

type ValidationError struct{ error }

type State struct {
	Revision  uint64          `json:"revision"`
	Drafts    map[string]Tool `json:"drafts"`
	Published map[string]Tool `json:"published"`
}

// Store is shared by the editor and the stdio server. The editor serializes
// mutations, and the server reads complete snapshots from disk.
type Store struct {
	path string
	mu   sync.Mutex
}

func NewStore(path string) *Store { return &Store{path: path} }

func (s *Store) Load() (State, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return State{Drafts: map[string]Tool{}, Published: map[string]Tool{}}, nil
	}
	if err != nil {
		return State{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var state State
	if err := decoder.Decode(&state); err != nil {
		return State{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return State{}, errors.New("expected a single CLI tool store document")
	}
	if state.Drafts == nil || state.Published == nil {
		return State{}, errors.New("CLI tool store requires drafts and published objects")
	}
	for name, draft := range state.Drafts {
		if err := ValidateName(name); err != nil || name != draft.Name {
			return State{}, errors.New("CLI tool store contains an invalid draft name")
		}
	}
	for name, tool := range state.Published {
		if name != tool.Name {
			return State{}, errors.New("CLI tool store contains an invalid published name")
		}
		if err := tool.Validate(); err != nil {
			return State{}, fmt.Errorf("invalid published tool %q: %w", name, err)
		}
	}
	return state, nil
}

func (s *Store) SaveDraft(tool Tool, create bool) error {
	if err := ValidateName(tool.Name); err != nil {
		return ValidationError{err}
	}
	return s.update(func(state *State) error {
		_, draft := state.Drafts[tool.Name]
		_, published := state.Published[tool.Name]
		exists := draft || published
		if create && exists {
			return ErrExists
		}
		if !create && !exists {
			return ErrNotFound
		}
		state.Drafts[tool.Name] = tool
		return nil
	})
}

// ImportDrafts adds a selection together without replacing any existing tools.
func (s *Store) ImportDrafts(tools []Tool) error {
	if len(tools) == 0 {
		return ValidationError{errors.New("select at least one command to import")}
	}
	return s.update(func(state *State) error {
		for _, tool := range tools {
			if err := tool.Validate(); err != nil {
				return ValidationError{fmt.Errorf("%q: %w", tool.Name, err)}
			}
			_, draft := state.Drafts[tool.Name]
			_, published := state.Published[tool.Name]
			if draft || published {
				return fmt.Errorf("%q: %w", tool.Name, ErrExists)
			}
			state.Drafts[tool.Name] = tool
		}
		return nil
	})
}

func (s *Store) Publish(name string) error {
	return s.update(func(state *State) error {
		tool, ok := state.Drafts[name]
		if !ok {
			return ErrNotFound
		}
		if err := tool.Validate(); err != nil {
			return ValidationError{err}
		}
		state.Published[name] = tool
		state.Revision++
		return nil
	})
}

func (s *Store) Unpublish(name string) error {
	return s.update(func(state *State) error {
		if _, ok := state.Published[name]; !ok {
			return ErrNotFound
		}
		delete(state.Published, name)
		state.Revision++
		return nil
	})
}

func (s *Store) update(change func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.Load()
	if err != nil {
		return err
	}
	if err := change(&state); err != nil {
		return err
	}
	return privatefile.WriteJSON(s.path, state)
}
