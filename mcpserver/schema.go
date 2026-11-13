package mcpserver

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
)

// The file suffixes a schema name is built from.
const (
	argumentsSuffix = "_arguments.json"
	outputSuffix    = "_output.json"
)

// SchemaSet loads a tool's JSON Schemas from an fs.FS. go:embed cannot reach
// outside its module, so the consuming repo embeds its schema tree and hands
// the fs.FS and the directory here; the set resolves
// "<dir>/<tool>_arguments.json" and "<dir>/<tool>_output.json".
type SchemaSet struct {
	fsys fs.FS
	dir  string
}

// NewSchemaSet returns the schemas under dir of fsys.
func NewSchemaSet(fsys fs.FS, dir string) *SchemaSet {
	return &SchemaSet{fsys: fsys, dir: dir}
}

// Arguments returns the raw JSON Schema of a tool's arguments.
func (ss *SchemaSet) Arguments(tool string) (json.RawMessage, error) {
	return ss.read(tool + argumentsSuffix)
}

// Output returns the raw JSON Schema of a tool's result. A tool without one
// gets a "no such file" error, which the caller may ignore.
func (ss *SchemaSet) Output(tool string) (json.RawMessage, error) {
	return ss.read(tool + outputSuffix)
}

// read returns the raw bytes of one schema file.
func (ss *SchemaSet) read(name string) (json.RawMessage, error) {
	file := path.Join(ss.dir, name)
	raw, err := fs.ReadFile(ss.fsys, file)
	if err != nil {
		return nil, fmt.Errorf("mcpserver: read schema %s: %w", file, err)
	}

	return raw, nil
}
