// Command vapidgen prints a new VAPID keypair.
//
// Usage:
//
//	go run go.ralva.dev/lib/webpush/cmd/vapidgen
//
// Keep the private key secret; the public key goes to the frontend.
package main

import (
	"fmt"
	"os"

	"go.ralva.dev/lib/webpush/vapid"
)

func main() {
	keys, err := vapid.GenerateKeys()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vapidgen: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("VAPID_PUBLIC_KEY=%s\nVAPID_PRIVATE_KEY=%s\n", keys.Public, keys.Private)
}
