package postgres_test

import (
	"fmt"

	"go.ralva.dev/lib/db/postgres"
)

func ExampleText() {
	// A nullable text column: empty is NULL, never the empty string.
	fmt.Println(postgres.Text("").Valid, postgres.Text("").String == "")

	value := postgres.Text("vip")
	fmt.Println(value.Valid, value.String)
	// Output: false true
	// true vip
}
