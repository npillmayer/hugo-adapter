package project

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

// Overrides applies explicit assignments and removals to a caller-supplied environment.
type Overrides struct {
	Set   map[string]string `yaml:"set,omitempty"`
	Unset []string          `yaml:"unset,omitempty"`
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate rejects invalid names, NUL values and duplicate or conflicting instructions.
func (o Overrides) Validate() error {
	seen := map[string]bool{}
	for k, v := range o.Set {
		if !envName.MatchString(k) || strings.ContainsRune(v, 0) {
			return fmt.Errorf("invalid explicit process-environment assignment")
		}
		seen[k] = true
	}
	for _, k := range o.Unset {
		if !envName.MatchString(k) || seen[k] {
			return fmt.Errorf("duplicate/conflicting process-environment instruction")
		}
		seen[k] = true
	}
	return nil
}

// Environment holds captured execution values in memory only. JSON and fmt
// deliberately expose names/redaction, never values. Entries explicitly opts
// into the values needed for a child process.
type Environment struct{ values map[string]string }

// Entries returns sorted NAME=VALUE strings for a child process. The result contains secrets.
func (e Environment) Entries() []string {
	out := make([]string, 0, len(e.values))
	for _, k := range sortedKeys(e.values) {
		out = append(out, k+"="+e.values[k])
	}
	return out
}

// Identity hashes all captured entries without exposing their values.
func (e Environment) Identity() contract.EnvironmentID {
	b, _ := json.Marshal(e.Entries())
	return contract.EnvironmentHash(b)
}

// Redacted returns a new map containing names and redaction markers only.
func (e Environment) Redacted() map[string]string {
	out := map[string]string{}
	for k := range e.values {
		out[k] = "<redacted>"
	}
	return out
}

// MarshalJSON emits redacted environment names rather than values.
func (e Environment) MarshalJSON() ([]byte, error) { return json.Marshal(e.Redacted()) }

// String formats redacted environment names rather than values.
func (e Environment) String() string { return fmt.Sprint(e.Redacted()) }

// GoString keeps Go-syntax formatting redacted as well.
func (e Environment) GoString() string { return e.String() }

// Apply validates and copies base, then removes Unset names and applies Set.
// It never reads the ambient process environment; nil base starts empty.
func (o Overrides) Apply(base []string) (Environment, error) {
	if err := o.Validate(); err != nil {
		return Environment{}, err
	}
	values := map[string]string{}
	for _, entry := range base {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || !envName.MatchString(k) || strings.ContainsRune(v, 0) {
			return Environment{}, fmt.Errorf("invalid captured environment entry")
		}
		if _, exists := values[k]; exists {
			return Environment{}, fmt.Errorf("duplicate captured environment name")
		}
		values[k] = v
	}
	for _, k := range o.Unset {
		delete(values, k)
	}
	for k, v := range o.Set {
		values[k] = v
	}
	return Environment{values}, nil
}

// EnvironmentChange is one set, unset or inherit edit. Inherit removes a saved
// override so the caller-supplied base environment can provide that name.
type EnvironmentChange struct{ Name, Action, Value string }

func editEnvironment(o Overrides, changes []EnvironmentChange) (Overrides, error) {
	next := Overrides{Set: map[string]string{}}
	for k, v := range o.Set {
		next.Set[k] = v
	}
	unset := map[string]bool{}
	for _, k := range o.Unset {
		unset[k] = true
	}
	seen := map[string]bool{}
	for _, c := range changes {
		if !envName.MatchString(c.Name) || seen[c.Name] {
			return Overrides{}, fmt.Errorf("duplicate/conflicting environment edit")
		}
		seen[c.Name] = true
		delete(next.Set, c.Name)
		delete(unset, c.Name)
		switch c.Action {
		case "set":
			next.Set[c.Name] = c.Value
		case "unset":
			if c.Value != "" {
				return Overrides{}, fmt.Errorf("unset takes no value")
			}
			unset[c.Name] = true
		case "inherit":
			if c.Value != "" {
				return Overrides{}, fmt.Errorf("inherit takes no value")
			}
		default:
			return Overrides{}, fmt.Errorf("unsupported environment edit")
		}
	}
	for k := range unset {
		next.Unset = append(next.Unset, k)
	}
	sort.Strings(next.Unset)
	return next, next.Validate()
}
