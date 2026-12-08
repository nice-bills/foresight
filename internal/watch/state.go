package watch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Record is what the watcher has done for one proposal. A proposal is
// "seen" as soon as it has a record, even if handling it failed; Failed
// records are retried a few times.
type Record struct {
	ID         int       `json:"id"`
	Title      string    `json:"title"`
	Status     string    `json:"status"`
	DetectedAt time.Time `json:"detected_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	Height  int64  `json:"height,omitempty"`
	TxIndex int    `json:"tx_index,omitempty"`
	TxHash  string `json:"tx_hash,omitempty"`
	Caller  string `json:"caller,omitempty"`
	Body    string `json:"body_file,omitempty"` // relative to the output dir

	Dry      bool   `json:"dry"`
	Done     bool   `json:"done"`
	Seeded   bool   `json:"seeded,omitempty"` // recorded as already present on the first run
	Attempts int    `json:"attempts"`
	Error    string `json:"error,omitempty"`
	Digest   string `json:"digest,omitempty"`

	JSONFile     string `json:"json_file,omitempty"`
	MarkdownFile string `json:"markdown_file,omitempty"`
}

// State is the watcher's memory, kept in one JSON file.
type State struct {
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
	// Seeded is set after the first successful list read. Existing proposals
	// are then already records, so later passes only see proposals that
	// appeared afterwards. A state file without the marker but with records
	// predates seeding and is treated as seeded.
	Seeded   bool      `json:"seeded,omitempty"`
	SeededAt time.Time `json:"seeded_at,omitempty"`
	// SeededCount is how many existing proposals the first run recorded as
	// seen without previewing them. Informational.
	SeededCount int             `json:"seeded_count,omitempty"`
	Proposals   map[int]*Record `json:"proposals"`
}

// LoadState reads path. A missing file is an empty state, not an error. A
// corrupt file is an error naming the path, never a silent empty state: a
// re-seed would otherwise hide every proposal that was already seen.
func LoadState(path string) (*State, error) {
	s := &State{Version: 1, Proposals: map[int]*Record{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("watch: read state %s: %w", path, err)
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("watch: parse state %s: %w", path, err)
	}
	if s.Proposals == nil {
		s.Proposals = map[int]*Record{}
	}
	if s.Version == 0 {
		s.Version = 1
	}
	return s, nil
}

// Save writes the state atomically, creating the parent directory.
func (s *State) Save(path string) error {
	s.UpdatedAt = time.Now().UTC()
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

// Seen reports whether id has a record.
func (s *State) Seen(id int) bool {
	_, ok := s.Proposals[id]
	return ok
}

// Get returns the record for id, if any.
func (s *State) Get(id int) (*Record, bool) {
	r, ok := s.Proposals[id]
	return r, ok
}

// Put stores a record.
func (s *State) Put(r *Record) {
	if s.Proposals == nil {
		s.Proposals = map[int]*Record{}
	}
	s.Proposals[r.ID] = r
}

// IDs returns the recorded proposal ids, ascending.
func (s *State) IDs() []int {
	out := make([]int, 0, len(s.Proposals))
	for id := range s.Proposals {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

// HeightBefore returns the creation height of the highest-id done proposal
// with id < below, or 0. It is a safe indexer start hint: proposals get
// sequential ids in creation order, so anything before that block cannot
// have created a later proposal.
func (s *State) HeightBefore(below int) int64 {
	var best int64
	for id, r := range s.Proposals {
		if id < below && r.Done && r.Height > best {
			best = r.Height
		}
	}
	return best
}

// Highest returns the largest recorded id, or -1 when empty.
func (s *State) Highest() int {
	ids := s.IDs()
	if len(ids) == 0 {
		return -1
	}
	return ids[len(ids)-1]
}
