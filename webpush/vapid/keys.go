package vapid

import (
	"fmt"

	webpushgo "github.com/SherClockHolmes/webpush-go"
)

// Keys is a VAPID keypair, both halves base64url-encoded without padding.
type Keys struct {
	// Public ships to the frontend as applicationServerKey.
	Public string
	// Private stays on the backend.
	Private string
}

// GenerateKeys creates a new VAPID keypair. Generate once per deployment and
// keep it: changing the public key invalidates every existing subscription.
func GenerateKeys() (Keys, error) {
	private, public, err := webpushgo.GenerateVAPIDKeys()
	if err != nil {
		return Keys{}, fmt.Errorf("vapid: generate keys: %w", err)
	}
	return Keys{Public: public, Private: private}, nil
}
