package email_test

import (
	"fmt"
	"log"

	"go.ralva.dev/lib/email"
)

func ExampleNewAddress() {
	from, err := email.NewAddress("noreply@example.com", "Example")
	if err != nil {
		log.Fatal(err)
	}

	msg := email.Message{From: from, To: []email.Address{from}, Subject: "hello", Text: "body"}
	fmt.Println(msg.Subject)
	// Output: hello
}
