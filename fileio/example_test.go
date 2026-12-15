package fileio_test

import (
	"fmt"
	"os"
	"path/filepath"

	"go.ralva.dev/lib/fileio"
)

func ExampleWriteFileAtomic() {
	dir, err := os.MkdirTemp("", "fileio-example-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "config.toml")
	if err := fileio.WriteFileAtomic(path, []byte("port = 8080\n"), 0o600); err != nil {
		panic(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(data))
	// Output: port = 8080
}
