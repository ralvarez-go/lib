package nats_test

import (
	"log"

	"go.ralva.dev/lib/nats"
)

func ExampleDial() {
	client, err := nats.Dial(nats.Config{URL: "nats://127.0.0.1:4222"})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
}
