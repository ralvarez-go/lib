package session

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/spf13/cobra"

	termformat "go.ralva.dev/lib/term/format"
)

// commands collects the runnable commands in root's subtree, in order,
// recursing through groups (which aren't runnable themselves) and through
// runnable commands that have subcommands of their own, so a view like
// "catalog" and its "catalog bundles" both appear.
func commands(root *cobra.Command, runnable func(*cobra.Command) bool) []*cobra.Command {
	var found []*cobra.Command
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, child := range cmd.Commands() {
			if child.Hidden || child.Deprecated != "" {
				continue
			}
			if isGroup(child) {
				walk(child)

				continue
			}
			if runnable(child) {
				found = append(found, child)
			}
			walk(child)
		}
	}
	walk(root)

	return found
}

// buildItems lists the runnable commands as picker items, ordered by root's
// cobra groups (ungrouped last, otherwise tree order). A group holding a single
// runnable command is collapsed to the group's own path.
func buildItems(root *cobra.Command, runnable func(*cobra.Command) bool) []item {
	cmds := commands(root, runnable)
	rank := make(map[*cobra.Command]int, len(cmds))
	items := make([]item, 0, len(cmds))
	for _, cmd := range cmds {
		top := topLevel(root, cmd)
		title, idx := groupOf(root, top)
		rank[cmd] = idx
		items = append(items, item{
			cmd:   cmd,
			path:  collapsedPath(root, cmd, runnable),
			group: title,
		})
	}
	slices.SortStableFunc(items, func(a, b item) int { return cmp.Compare(rank[a.cmd], rank[b.cmd]) })

	return items
}

// floatRecent moves the items whose path is in recent to the front, in recent's
// order, keeping the rest in their existing order.
func floatRecent(items []item, recent []string) []item {
	byPath := make(map[string]item, len(items))
	for _, it := range items {
		byPath[it.path] = it
	}

	out := make([]item, 0, len(items))
	seen := make(map[string]bool, len(recent))
	for _, path := range recent {
		if it, ok := byPath[path]; ok && !seen[path] {
			seen[path] = true
			out = append(out, it)
		}
	}
	for _, it := range items {
		if !seen[it.path] {
			out = append(out, it)
		}
	}

	return out
}

// topLevel is the ancestor of cmd (or cmd itself) directly below root.
func topLevel(root, cmd *cobra.Command) *cobra.Command {
	top := cmd
	for top.Parent() != nil && top.Parent() != root {
		top = top.Parent()
	}

	return top
}

// groupOf is the title and position of top's cobra group on root; ungrouped
// commands get an empty title and sort after every group.
func groupOf(root, top *cobra.Command) (title string, rank int) {
	groups := root.Groups()
	for i, g := range groups {
		if g.ID == top.GroupID {
			return g.Title, i
		}
	}

	return "", len(groups)
}

// collapsedPath is cmd's path, cut at the first ancestor group that holds only
// this one runnable command ("report" instead of "report cashflow").
func collapsedPath(root, cmd *cobra.Command, runnable func(*cobra.Command) bool) string {
	var chain []*cobra.Command
	for c := cmd; c != nil && c != root && c.Parent() != nil; c = c.Parent() {
		chain = append([]*cobra.Command{c}, chain...)
	}
	for _, c := range chain[:max(0, len(chain)-1)] {
		// A runnable ancestor is an entry of its own: collapsing onto it would
		// list the same path twice.
		if isGroup(c) && len(commands(c, runnable)) == 1 {
			return pathBelow(root, c)
		}
	}

	return pathBelow(root, cmd)
}

// isGroup reports whether cmd only groups subcommands and has no action of its
// own.
func isGroup(cmd *cobra.Command) bool {
	return cmd.RunE == nil && cmd.Run == nil
}

// pathBelow is cmd's path after root ("report cashflow").
func pathBelow(root, cmd *cobra.Command) string {
	var parts []string
	for c := cmd; c != nil && c != root && c.Parent() != nil; c = c.Parent() {
		parts = append([]string{c.Name()}, parts...)
	}

	return strings.Join(parts, " ")
}

// argvPath is the full path including the root name.
func argvPath(root, cmd *cobra.Command) []string {
	return append([]string{root.Name()}, strings.Fields(pathBelow(root, cmd))...)
}

// Title implements list.Item.
func (i item) Title() string { return i.path }

// Description implements list.Item: the command's short help. The cobra group
// is drawn as a section header by groupDelegate, not folded in here.
func (i item) Description() string { return i.cmd.Short }

// FilterValue implements list.Item.
func (i item) FilterValue() string { return i.path }

// newGroupDelegate builds a group-aware delegate on top of the default one,
// sized so the header line fits one row per item.
func newGroupDelegate(colors termformat.Theme) groupDelegate {
	delegate := list.NewDefaultDelegate()
	delegate.SetHeight(groupItemHeight)
	delegate.SetSpacing(0)
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.Foreground(colors.Accent)
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.Foreground(colors.Accent)

	return groupDelegate{DefaultDelegate: delegate, colors: colors}
}

// tintPaginator bakes the theme into the list's page indicator: the dots are
// rendered from strings the paginator captured at construction, so they are
// recolored here, while the arabic fallback is styled at render time.
func tintPaginator(l *list.Model, colors termformat.Theme) {
	l.Paginator.ActiveDot = l.Styles.ActivePaginationDot.Foreground(colors.Accent).String()
	l.Paginator.InactiveDot = l.Styles.InactivePaginationDot.Foreground(colors.Muted).String()
	l.Styles.ArabicPagination = l.Styles.ArabicPagination.Foreground(colors.Muted)
}

// Render draws the group header (or a blank line) above the default title and
// description rendering.
func (d groupDelegate) Render(w io.Writer, m list.Model, index int, entry list.Item) {
	prefix := "\n"
	if it, ok := entry.(item); ok && it.group != "" && d.startsGroup(m, index, it.group) {
		prefix = d.colors.SectionHeaderStyle().Render(it.group) + "\n"
	}
	_, _ = fmt.Fprint(w, prefix)

	d.DefaultDelegate.Render(w, m, index, entry)
}

// startsGroup reports whether the item at index opens a new group: it is the
// first visible item, or the previous visible item belongs to another group.
func (d groupDelegate) startsGroup(m list.Model, index int, group string) bool {
	if index == 0 {
		return true
	}
	visible := m.VisibleItems()
	if index-1 >= len(visible) {
		return true
	}
	previous, ok := visible[index-1].(item)

	return !ok || previous.group != group
}
