package obs_test

import (
	"fmt"

	"go.ralva.dev/lib/obs"
)

func ExampleParseLevel() {
	// Every binary takes its level from the environment; this is the one parser
	// they share, with "warning" as an alias and info as the fallback.
	fmt.Println(obs.ParseLevel("WARN"), obs.ParseLevel("nonsense"))
	// Output: WARN INFO
}
