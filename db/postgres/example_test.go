package postgres_test

import (
	"fmt"

	"go.ralva.dev/lib/db/postgres"
)

func ExampleText() {
	// A nullable text column: Text is present, OptText was nil.
	value := postgres.Text("vip")
	fmt.Println(value.Valid, value.String)

	fmt.Println(postgres.OptText(nil).Valid)
	// Output: true vip
	// false
}
