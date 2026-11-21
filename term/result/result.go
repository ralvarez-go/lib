package result

// Result is what a captured command run produced: a breadcrumb, any plain
// messages, and either one or more pages (tables, and/or panels such as a
// chart) or a raw payload (e.g. JSON/YAML) to render. Pages and Raw are
// mutually exclusive content modes — when Tables is empty, a non-empty Raw is
// shown in a scrollable viewport instead.
type Result struct {
	Breadcrumb string
	Raw        string
	Messages   []string
	Tables     []Data
}
