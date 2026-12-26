package grpc_test

import (
	"testing"
	"time"

	grpclib "go.ralva.dev/lib/rpc/grpc"
)

func TestDefaultKeepaliveAndMessageSize(t *testing.T) {
	t.Parallel()

	params := grpclib.DefaultKeepaliveParams()
	if params.Time != 2*time.Minute {
		t.Errorf("Time = %v, want 2m", params.Time)
	}
	if params.Timeout != 20*time.Second {
		t.Errorf("Timeout = %v, want 20s", params.Timeout)
	}
	if params.MaxConnectionAge != grpclib.DefaultMaxConnectionAge {
		t.Errorf("MaxConnectionAge = %v, want %v", params.MaxConnectionAge, grpclib.DefaultMaxConnectionAge)
	}
	if params.MaxConnectionAgeGrace != grpclib.DefaultMaxConnectionAgeGrace {
		t.Errorf(
			"MaxConnectionAgeGrace = %v, want %v",
			params.MaxConnectionAgeGrace,
			grpclib.DefaultMaxConnectionAgeGrace,
		)
	}

	policy := grpclib.DefaultKeepalivePolicy()
	if policy.MinTime != 30*time.Second {
		t.Errorf("MinTime = %v, want 30s", policy.MinTime)
	}
	if !policy.PermitWithoutStream {
		t.Error("PermitWithoutStream = false, want true")
	}
	if grpclib.DefaultMaxMessageBytes != 4<<20 {
		t.Errorf("DefaultMaxMessageBytes = %d, want %d", grpclib.DefaultMaxMessageBytes, 4<<20)
	}
}
