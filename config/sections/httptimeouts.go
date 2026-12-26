package sections

import (
	"errors"
	"time"
)

// HTTPTimeouts holds per-listener HTTP server timeout overrides. Zero leaves
// the lifecycle default in place.
type HTTPTimeouts struct {
	ReadHeaderTimeout time.Duration `mapstructure:"read_header_timeout"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout"`
	WriteTimeout      time.Duration `mapstructure:"write_timeout"`
	IdleTimeout       time.Duration `mapstructure:"idle_timeout"`
}

// Validate rejects negative timeout durations.
func (c HTTPTimeouts) Validate() error {
	var errs []error
	if c.ReadHeaderTimeout < 0 {
		errs = append(errs, errors.New("http.read_header_timeout must not be negative"))
	}
	if c.ReadTimeout < 0 {
		errs = append(errs, errors.New("http.read_timeout must not be negative"))
	}
	if c.WriteTimeout < 0 {
		errs = append(errs, errors.New("http.write_timeout must not be negative"))
	}
	if c.IdleTimeout < 0 {
		errs = append(errs, errors.New("http.idle_timeout must not be negative"))
	}

	return errors.Join(errs...)
}
