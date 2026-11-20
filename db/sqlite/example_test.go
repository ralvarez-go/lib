package sqlite_test

import (
	"context"
	"log"

	"go.ralva.dev/lib/db/sqlite"
)

func ExampleOpenMemory() {
	db, err := sqlite.OpenMemory(context.Background(), sqlite.Config{})
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if err := db.PingContext(context.Background()); err != nil {
		log.Fatal(err)
	}
}
