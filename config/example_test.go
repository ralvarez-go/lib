package config_test

import (
	"fmt"

	"go.ralva.dev/lib/config"
)

func ExampleFileSecretName() {
	// A deployment that mounts DB_PASSWORD as a file sets DB_PASSWORD_FILE;
	// ReadFileSecret reads it without touching the environment.
	fmt.Println(config.FileSecretName("DB_PASSWORD"))
	// Output: DB_PASSWORD_FILE
}
