package ratelimit_test

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.ralva.dev/lib/ratelimit"
	"go.ralva.dev/lib/ratelimit/memory"
)

func ExamplePerWindow() {
	limiter, err := memory.New(ratelimit.PerWindow(1, time.Minute))
	if err != nil {
		log.Fatal(err)
	}

	first, _ := limiter.Allow(context.Background(), "user-1")
	second, _ := limiter.Allow(context.Background(), "user-1")

	fmt.Println(first.Allowed, second.Allowed)
	// Output: true false
}
