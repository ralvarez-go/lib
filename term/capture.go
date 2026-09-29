package termkit

type (
	// Panel is a page of non-tabular content in a captured result: a rendered
	// chart, a diff, or any block that isn't a table. ResultView shows it as its
	// own page (alongside any tables, in capture order) and calls View with the
	// current content size, so a panel can reflow when the terminal resizes —
	// unlike a pre-rendered string, which would be stuck at one width.
	//
	// It lives in the root package so ResultView can page through panels without
	// importing a content library (e.g. termkit/chart, which imports this package
	// and would otherwise cycle).
	Panel interface {
		// Title is the page label, shown like a table's title while paging; it
		// may be empty.
		Title() string
		// View renders the panel at the given content width and height.
		View(width, height int) string
	}

	// Data is one table a command would have rendered: its column headers and the
	// rows, captured instead of written so a caller can render them with its own
	// table widget. Title is optional — a label for this table when a captured
	// run produces more than one (e.g. one per scanned section), shown by
	// ResultView when switching between them; empty when there's only ever one.
	//
	// IDs and Actions are optional and only used together: IDs names each row
	// (e.g. a skill name) independently of how it's displayed, 1:1 with Rows,
	// and Actions lists the keybindings offered for the row currently selected
	// in this table. ResultView reports the selected row's ID when an Action
	// fires — see RowAction and RowActionMsg.
	//
	// Panel, when non-nil, makes this entry a panel page instead of a table:
	// Headers/Rows/IDs/Actions are ignored and ResultView renders Panel.View at
	// the current content size. Use Capture.AddPanel rather than setting this by
	// hand.
	Data struct {
		Panel   Panel
		Title   string
		Headers []string
		Rows    [][]any
		IDs     []string
		Actions []RowAction
	}

	// RowAction is a keybinding offered for the row currently selected in a
	// Data's table (e.g. Key "i", Label "install"), shown in the result view's
	// help line. Pressing Key reports a RowActionMsg instead of ResultView
	// handling it itself, so the caller decides what the action does. Key must
	// not collide with the result view's own keys (Close, NextPage, PrevPage,
	// Sort, Filter) or the scrolling keys the active table/viewport consumes.
	RowAction struct {
		Key   string
		Label string
	}

	// RowActionMsg reports that a RowAction fired while a ResultView was
	// showing: Key is the RowAction.Key pressed, ID is the selected row's
	// Data.IDs entry (empty if the table set no IDs or the selection is out of
	// range), and Table/Row are the table and row index it fired on.
	RowActionMsg struct {
		ID    string
		Key   string
		Table int
		Row   int
	}

	// Capture collects the tables, panels, plain messages, and raw payload a
	// command emits instead of writing them to a writer, so a caller can render
	// them natively. Raw is for non-tabular output (e.g. -o json) — see Result and
	// ResultView, which show it in a scrollable viewport instead of a page.
	Capture struct {
		raw      string
		tables   []Data
		messages []string
	}
)

// AddTable records one table in render order.
func (c *Capture) AddTable(d Data) {
	c.tables = append(c.tables, d)
}

// AddPanel records one panel (non-tabular) page in render order, interleaved
// with tables so ResultView's page order matches the order a command emits
// them in. A nil panel is ignored.
func (c *Capture) AddPanel(p Panel) {
	if p == nil {
		return
	}
	c.tables = append(c.tables, Data{Title: p.Title(), Panel: p})
}

// AddMessage records one plain message in render order.
func (c *Capture) AddMessage(msg string) {
	c.messages = append(c.messages, msg)
}

// Tables returns the captured table and panel pages, in render order. A
// returned Data with a non-nil Panel is a panel page, not a table.
func (c *Capture) Tables() []Data {
	return c.tables
}

// Panels returns just the captured panel pages, in render order.
func (c *Capture) Panels() []Panel {
	panels := make([]Panel, 0, len(c.tables))
	for _, d := range c.tables {
		if d.Panel != nil {
			panels = append(panels, d.Panel)
		}
	}
	return panels
}

// Messages returns the plain messages captured so far, in render order.
func (c *Capture) Messages() []string {
	return c.messages
}

// SetRaw records a raw (non-tabular) payload, e.g. a JSON/YAML dump. It's
// mutually exclusive with pages in how ResultView renders them — a caller
// populating Raw should not also add tables or panels for the same run.
func (c *Capture) SetRaw(raw string) {
	c.raw = raw
}

// Raw returns the raw payload set via SetRaw, or "" if none was set.
func (c *Capture) Raw() string {
	return c.raw
}
