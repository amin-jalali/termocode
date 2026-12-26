// Package features is the list of the big parts of termocode a user can
// turn on or off (owner 2026-12-26: "by default we shouldn't see
// database + k8s"). A part that is off is hidden everywhere: its activity
// bar icon and side view, its command palette commands, its menu items
// and keys, its views on the web panel, and its AI tool group.
//
// The core (explorer, editor, terminal, search, git, AI chat) is always
// on and is not in the list.
//
// Each part is one bool key in config.json, "feature_<id>". A key that is
// not there takes the part's default. TERMOCODE_FEATURES=all starts every
// part on (config.json still wins).
package features

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/amin-jalali/termocode/internal/cfgfile"
)

// The part ids.
const (
	Databases  = "databases"
	Containers = "containers"
	Kubernetes = "kubernetes"
	HTTP       = "http"
	Workflows  = "workflows"
	Testing    = "testing"
)

// EnvDefaults names the environment variable that changes the defaults:
// "all" starts every part on.
const EnvDefaults = "TERMOCODE_FEATURES"

// Part is one big part of termocode.
type Part struct {
	ID      string
	Name    string // "Databases"
	About   string // one short line for the Features list
	Default bool
	// AIGroups are the AI tool groups (app/ai_tool_groups.go) that are
	// off while the part is off.
	AIGroups []string
	// Titles are the command palette title prefixes of the part.
	Titles []string
}

// Parts is every part, in the order the Features list shows them.
var Parts = []Part{
	{ID: Databases, Name: "Databases", About: "database connections, SQL consoles, tables and Redis",
		AIGroups: []string{"db"}, Titles: []string{"Databases:"}},
	{ID: Containers, Name: "Containers", About: "Docker and Podman: containers, images, compose and dev services",
		AIGroups: []string{"containers", "services"}, Titles: []string{"Containers:"}},
	{ID: Kubernetes, Name: "Kubernetes", About: "clusters: pods, logs, Helm and manifests",
		AIGroups: []string{"kube"}, Titles: []string{"Kubernetes:"}},
	{ID: HTTP, Name: "HTTP client", About: ".http request files: send, environments, history",
		AIGroups: []string{"http"}, Titles: []string{"HTTP:"}},
	{ID: Workflows, Name: "Workflows", Default: true, About: "the project's AI workflows: run, schedule, history",
		AIGroups: []string{"workflows"}, Titles: []string{"Workflows:", "AI: New Workflow"}},
	{ID: Testing, Name: "Testing", Default: true, About: "the test explorer: find, run and debug tests",
		AIGroups: []string{"tests"}, Titles: []string{"Testing:"}},
}

// Key is the config.json key of part id.
func Key(id string) string { return "feature_" + id }

// Find returns the part with id.
func Find(id string) (Part, bool) {
	for _, p := range Parts {
		if p.ID == id {
			return p, true
		}
	}
	return Part{}, false
}

// ForAIGroup returns the part an AI tool group belongs to (false: a core
// group).
func ForAIGroup(group string) (Part, bool) {
	for _, p := range Parts {
		for _, g := range p.AIGroups {
			if g == group {
				return p, true
			}
		}
	}
	return Part{}, false
}

// ForTitle returns the part a command palette title belongs to (false:
// a core command).
func ForTitle(title string) (Part, bool) {
	for _, p := range Parts {
		for _, pre := range p.Titles {
			if strings.HasPrefix(title, pre) {
				return p, true
			}
		}
	}
	return Part{}, false
}

// Set is the on/off state of the parts by id. A nil Set is the defaults.
type Set map[string]bool

// On reports whether part id is on. An id not in Parts (the core) is
// always on.
func (s Set) On(id string) bool {
	if v, ok := s[id]; ok {
		return v
	}
	p, ok := Find(id)
	return !ok || p.Default
}

// Off lists the parts that are off, in Parts order.
func (s Set) Off() []string {
	var out []string
	for _, p := range Parts {
		if !s.On(p.ID) {
			out = append(out, p.ID)
		}
	}
	return out
}

// Defaults is the state when config.json sets nothing.
func Defaults() Set {
	all := strings.TrimSpace(os.Getenv(EnvDefaults)) == "all"
	s := Set{}
	for _, p := range Parts {
		s[p.ID] = p.Default || all
	}
	return s
}

// Load reads the parts' state from config.json at path. A missing or
// broken file, or a key that is not a bool, takes the default.
func Load(path string) Set {
	s := Defaults()
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return s
	}
	for _, p := range Parts {
		var v bool
		if r, ok := raw[Key(p.ID)]; ok && json.Unmarshal(r, &v) == nil {
			s[p.ID] = v
		}
	}
	return s
}

// Save sets part id on or off in config.json at path, keeping every
// other key. A file that is not valid JSON is not changed.
func Save(path, id string, on bool) error {
	if _, ok := Find(id); !ok {
		return fmt.Errorf("no part named %q", id)
	}
	return cfgfile.Update(path, func(m map[string]any) error {
		m[Key(id)] = on
		return nil
	})
}
