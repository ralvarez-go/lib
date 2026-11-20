package secrets_test

import (
	"fmt"

	"go.ralva.dev/lib/secrets"
)

func ExampleValidName() {
	fmt.Println(secrets.ValidName("identity/db/password"), secrets.ValidName("../escape"))
	// Output: true false
}
