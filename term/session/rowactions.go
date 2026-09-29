package session

import (
	"sort"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/ralvarezdev/termkit"
)

// Scope returns the flag values a row action's target should run with, for the
// captured table the action fired on. It lets a view whose tables cover
// different scopes — e.g. status renders one table per target directory — run
// the target under the scope of the table the selected row came from. A nil
// return means the target runs with only the flags copied from the source run.
type Scope func(table termkit.Data) map[string]string

// ArgsFunc builds a row action's argv from the selected row's ID and the
// captured table it fired on. Use it to prefill the target's form fields from
// the row's values (e.g. an `issues update` action passing the row's title and
// status), rather than only the row's ID.
type ArgsFunc func(id string, table termkit.Data) []string

// RowActions records, per table-view command, the row actions offered while its
// captured result is showing, and resolves a fired key back into a runnable
// command. It replaces the per-CLI registries a consumer would otherwise
// re-implement: one value owns the mapping, so it holds no package-global state
// and is safe for concurrent use.
//
// A consumer registers actions when it wires its command tree, then uses For
// when building a captured table's termkit.Data.Actions and Resolve as
// Config.RowAction.
type RowActions struct {
	m  map[*cobra.Command]map[string]rowActionEntry
	mu sync.RWMutex
}

// rowActionEntry is one keybinding: the command to run, how the selected row's
// ID reaches it, and the extra scope to apply.
type rowActionEntry struct {
	target  *cobra.Command
	args    ArgsFunc
	scope   Scope
	label   string
	flag    string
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

// MarkArgs is Mark for a target whose form should open prefilled from the row:
// fn builds the argv (see ArgsFunc), so the target's flags start at the row's
// values instead of only the row's ID. Inherited flags are still carried over.
func (r *RowActions) MarkArgs(
	source *cobra.Command, key, label string, target *cobra.Command, fn ArgsFunc,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m[source] == nil {
		r.m[source] = map[string]rowActionEntry{}
	}
	r.m[source][key] = rowActionEntry{label: label, target: target, args: fn}
}

// MarkScoped is MarkFlag with a scope resolver: when the source view's tables
// cover more than one scope, scope picks the flag values target runs with from
// the table the action fired on (see Scope). A nil scope behaves like Mark.
func (r *RowActions) MarkScoped(
	source *cobra.Command, key, label string, target *cobra.Command, scope Scope,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m[source] == nil {
		r.m[source] = map[string]rowActionEntry{}
	}
	r.m[source][key] = rowActionEntry{label: label, target: target, scope: scope}
}

// Inherit makes source's row action key carry the named flags over to its
// target whenever the run that produced the result set them. Both commands must
// define the flags.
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
// target and the arguments to run it with, carrying over the inherited flags
// the source run set and the scope flags the fired table adds, then the action's
// own arguments (ArgsFunc output, the ID as a flag value, or the ID positional).
func (r *RowActions) Resolve(ev RowActionEvent) (*cobra.Command, []string, bool) {
	r.mu.RLock()
	e, ok := r.m[ev.Source][ev.Key]
	r.mu.RUnlock()
	if !ok || ev.ID == "" {
		return nil, nil, false
	}

	args := inheritedFlagArgs(e.target, ev.SourceArgv, e.inherit)
	args = append(args, scopeFlagArgs(e.target, e.scope, ev.Table)...)
	switch {
	case e.args != nil:
		args = append(args, e.args(ev.ID, ev.Table)...)
	case e.flag != "":
		args = append(args, "--"+e.flag+"="+ev.ID)
	default:
		args = append(args, ev.ID)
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

// inheritedFlagArgs returns the --flag[=value] arguments for each named flag
// srcArgv set and target defines, so running target for a row action carries
// over the same scope filters source was browsed with. It reads srcArgv
// directly rather than re-parsing source, so it never mutates the source
// command's flag state.
func inheritedFlagArgs(target *cobra.Command, srcArgv, names []string) []string {
	var args []string
	for _, name := range names {
		tgtFlag := target.Flags().Lookup(name)
		if tgtFlag == nil {
			continue
		}
		value, ok := argvFlagValue(srcArgv, name, tgtFlag.Value.Type() == "bool")
		if !ok {
			continue
		}
		args = append(args, flagArg(tgtFlag, value))
	}
	return args
}

// argvFlagValue returns the value argv sets for the flag name: "true" for a bare
// bool --name, the next argument for a bare value flag (--name value), or the
// text after --name=.
func argvFlagValue(argv []string, name string, isBool bool) (string, bool) {
	for i, arg := range argv {
		if arg == "--"+name {
			if isBool {
				return "true", true
			}
			if i+1 < len(argv) {
				return argv[i+1], true
			}
			return "", false
		}
		if value, ok := strings.CutPrefix(arg, "--"+name+"="); ok {
			return value, true
		}
	}
	return "", false
}

// scopeFlagArgs returns the --flag[=value] arguments for the flags scope
// resolves from table, skipping any flag target doesn't define. Names are
// sorted so the argv is deterministic.
func scopeFlagArgs(target *cobra.Command, scope Scope, table termkit.Data) []string {
	if scope == nil {
		return nil
	}

	values := scope(table)
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)

	var args []string
	for _, name := range names {
		flag := target.Flags().Lookup(name)
		if flag == nil {
			continue
		}
		args = append(args, flagArg(flag, values[name]))
	}
	return args
}

// flagArg builds one --name or --name=value argument for flag, using the bare
// boolean form when the flag is a bool.
func flagArg(flag *pflag.Flag, value string) string {
	if flag.Value.Type() == "bool" {
		if value == "true" {
			return "--" + flag.Name
		}
		return "--" + flag.Name + "=false"
	}
	return "--" + flag.Name + "=" + value
}
