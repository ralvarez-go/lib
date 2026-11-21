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

	err = db.PingContext(context.Background())
	_ = db.Close()
	if err != nil {
		log.Fatal(err)
	}
}
