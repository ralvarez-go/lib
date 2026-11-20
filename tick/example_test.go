package tick_test

import (
	"context"
	"log"

	"go.ralva.dev/lib/tick"
)

func ExampleStart() {
	ctx := context.Background()
	if _, err := tick.Start(ctx, 0, tick.Config{}, func(context.Context) error { return nil }); err != nil {
		log.Println(err) // tick: interval must be positive
	}
}
