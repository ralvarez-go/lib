package session

import (
	"slices"
	"sort"
	"sync"

	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
)

// RowActions records, per table-view command, the row actions offered while its
// captured result is showing, and resolves a fired key back into a runnable
// command. It replaces the per-CLI registries a consumer would otherwise
// re-implement: one value owns the mapping, so it holds no package-global
// state and is safe for concurrent use.
//
// A consumer registers actions when it wires its command tree, then uses For
// when building a captured table's termkit.Data.Actions and Resolve as
// Config.RowAction.
type RowActions struct {
	m  map[*cobra.Command]map[string]rowActionEntry
	mu sync.RWMutex
}

// rowActionEntry is one keybinding: the command to run and how the selected
// row's ID reaches it.
type rowActionEntry struct {
	target *cobra.Command
	label  string
	// flag, when set, names the flag the row's ID is passed as (e.g. --project
	// for `issues list --project <id>`); when empty the ID is a positional
	// argument.
	flag string
	// inherit names bool flags copied onto the target's argv when the source
	// run had them set (e.g. --local, so a local list drills into local rows).
	inherit []string
}

// NewRowActions returns an empty registry.
func NewRowActions() *RowActions {
	return &RowActions{m: map[*cobra.Command]map[string]rowActionEntry{}}
}

// Mark records that, while source's captured result is showing, pressing key
// runs target with the selected row's ID as its sole positional argument.
func (r *RowActions) Mark(source *cobra.Command, key, label string, target *cobra.Command) {
	r.mark(source, key, label, target, "")
}

// MarkFlag is Mark for a target that takes the row's ID as a flag value rather
// than a positional argument, e.g. `issues list --project <id>`.
func (r *RowActions) MarkFlag(source *cobra.Command, key, label string, target *cobra.Command, flag string) {
	r.mark(source, key, label, target, flag)
}

// Inherit makes source's row action key carry the named bool flags over to its
// target whenever the run that produced the result had them set. Both commands
// must define the flags.
func (r *RowActions) Inherit(source *cobra.Command, key string, flags ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.m[source][key]
	if !ok {
		panic("session: Inherit: no row action " + key)
	}
	e.inherit = flags
	r.m[source][key] = e
}

// For returns source's row-action hints, sorted by key, for building a captured
// table's termkit.Data.Actions.
func (r *RowActions) For(source *cobra.Command) []termkit.RowAction {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entries := r.m[source]
	if len(entries) == 0 {
		return nil
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]termkit.RowAction, len(keys))
	for i, k := range keys {
		out[i] = termkit.RowAction{Key: k, Label: entries[k].label}
	}
	return out
}

// Resolve is the Config.RowAction: it turns a fired key into the registered
// target and the arguments to run it with, carrying over any inherited bool
// flags the source run set.
func (r *RowActions) Resolve(ev RowActionEvent) (*cobra.Command, []string, bool) {
	r.mu.RLock()
	e, ok := r.m[ev.Source][ev.Key]
	r.mu.RUnlock()
	if !ok || ev.ID == "" {
		return nil, nil, false
	}

	var args []string
	if e.flag != "" {
		args = append(args, "--"+e.flag+"="+ev.ID)
	} else {
		args = append(args, ev.ID)
	}
	for _, name := range e.inherit {
		if argvHasBoolFlag(ev.SourceArgv, name) {
			args = append(args, "--"+name)
		}
	}

	return e.target, args, true
}

// mark is the shared body of Mark and MarkFlag.
func (r *RowActions) mark(source *cobra.Command, key, label string, target *cobra.Command, flag string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m[source] == nil {
		r.m[source] = map[string]rowActionEntry{}
	}
	r.m[source][key] = rowActionEntry{label: label, target: target, flag: flag}
}

// argvHasBoolFlag reports whether argv sets the bool flag name to true.
func argvHasBoolFlag(argv []string, name string) bool {
	return slices.Contains(argv, "--"+name) || slices.Contains(argv, "--"+name+"=true")
}
