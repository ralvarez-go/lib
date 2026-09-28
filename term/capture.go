package termkit

// Data is one table a command would have rendered: its column headers and the
// rows, captured instead of written so a caller can render them with its own
// table widget. Title is optional — a label for this table when a captured
// run produces more than one (e.g. one per scanned section), shown by
// ResultView when switching between them; empty when there's only ever one.
type Data struct {
	Title   string
	Headers []string
	Rows    [][]any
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
