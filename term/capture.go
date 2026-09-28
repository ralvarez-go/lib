package termkit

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
type Data struct {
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
// not collide with a reserved ResultView key ("esc", "q", "tab",
// "shift+tab") or the scrolling keys the active table/viewport consumes.
type RowAction struct {
	Key   string
	Label string
}

// RowActionMsg reports that a RowAction fired while a ResultView was
// showing: Key is the RowAction.Key pressed, ID is the selected row's
// Data.IDs entry (empty if the table set no IDs or the selection is out of
// range), and Table/Row are the table and row index it fired on.
type RowActionMsg struct {
	Table int
	Row   int
	ID    string
	Key   string
}

// Capture collects the tables, plain messages, and raw payload a command
// emits instead of writing them to a writer, so a caller can render them
// natively. Raw is for non-tabular output (e.g. -o json) — see Result and
// ResultView, which show it in a scrollable viewport instead of a table.
type Capture struct {
	tables   []Data
	messages []string
	raw      string
}

// AddTable records one table in render order.
func (c *Capture) AddTable(d Data) {
	c.tables = append(c.tables, d)
}

// AddMessage records one plain message in render order.
func (c *Capture) AddMessage(msg string) {
	c.messages = append(c.messages, msg)
}

// Tables returns the tables captured so far, in render order.
func (c *Capture) Tables() []Data {
	return c.tables
}

// Messages returns the plain messages captured so far, in render order.
func (c *Capture) Messages() []string {
	return c.messages
}

// SetRaw records a raw (non-tabular) payload, e.g. a JSON/YAML dump. It's
// mutually exclusive with tables in how ResultView renders them — a caller
// populating Raw should not also add tables for the same run.
func (c *Capture) SetRaw(raw string) {
	c.raw = raw
}

// Raw returns the raw payload set via SetRaw, or "" if none was set.
func (c *Capture) Raw() string {
	return c.raw
}
