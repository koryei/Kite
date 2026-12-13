package history

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Found is where the agents keep their history of one project.
type Found struct {
	Claude []string // Claude Code's folder for the project
	Codex  []string // Codex session files started in the project
}

// Paths lists everything found, ready for Load.
func (f Found) Paths() []string { return append(append([]string{}, f.Claude...), f.Codex...) }

// Discover looks in each agent's own folder for sessions that ran in project,
// which must be a full path.
func Discover(project, claudeHome, codexHome string) Found {
	var found Found
	// Claude Code names a project's folder after its path, with every other
	// character turned into a dash.
	name := strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '-'
	}, project)
	folder := filepath.Join(claudeHome, "projects", name)
	if files, err := filepath.Glob(filepath.Join(folder, "*.jsonl")); err == nil && len(files) > 0 {
		found.Claude = []string{folder}
	}
	// Codex files are filed by date, and each one says where it was started.
	// Folders that cannot be read are passed over.
	_ = filepath.WalkDir(filepath.Join(codexHome, "sessions"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".jsonl" && startedIn(path, project) {
			found.Codex = append(found.Codex, path)
		}
		return nil
	})
	return found
}

// startedIn reports whether a Codex session file began in the project.
func startedIn(path, project string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var first struct {
		Type    string `json:"type"`
		Payload struct {
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	// Only the first line is read; it can be long, so no line limit applies.
	err = json.NewDecoder(bufio.NewReader(f)).Decode(&first)
	return err == nil && first.Type == "session_meta" && first.Payload.Cwd == project
}
