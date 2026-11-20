package errkind_test

import (
	"errors"
	"fmt"

	"go.ralva.dev/lib/errkind"
)

func ExampleKindOf() {
	err := errkind.New(errkind.KindNotFound, errors.New("loan not found"))

	kind, ok := errkind.KindOf(err)
	fmt.Println(kind == errkind.KindNotFound, ok)
	// Output: true true
}
