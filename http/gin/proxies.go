package gin

import (
	"fmt"

	"github.com/gin-gonic/gin"
)

// SetTrustedProxies configures the reverse-proxy CIDRs/IPs whose forwarded
// client IP headers Gin trusts. Passing nil or an empty slice disables proxy
// trust so clients cannot spoof X-Forwarded-For headers.
func SetTrustedProxies(engine *gin.Engine, proxies []string) error {
	if len(proxies) == 0 {
		if err := engine.SetTrustedProxies(nil); err != nil {
			return fmt.Errorf("gin: disable trusted proxies: %w", err)
		}

		return nil
	}
	if err := engine.SetTrustedProxies(proxies); err != nil {
		return fmt.Errorf("gin: set trusted proxies: %w", err)
	}

	return nil
}
