package connectrpckit

import (
	"net/http"

	"connectrpc.com/connect"
	"connectrpc.com/grpchealth"
)

// HealthHandle controls the standard gRPC health service
// (grpc.health.v1.Health) exposed over Connect. Register it on a ServeMux with
// [HealthHandle.Register], then flip the serving status as dependencies come
// up or drain.
type HealthHandle struct {
	checker *grpchealth.StaticChecker
}

// NewHealthHandle returns a handle whose named services start SERVING. The
// names are the fully-qualified protobuf service names (for example
// "ralvarezdev.identity.v1.PoolService"); pass "" for the whole process.
func NewHealthHandle(services ...string) *HealthHandle {
	if len(services) == 0 {
		services = []string{""}
	}

	return &HealthHandle{checker: grpchealth.NewStaticChecker(services...)}
}

// SetServing sets one service's status. Pass "" for the overall process. Mark
// a service NOT_SERVING before a drain, and SERVING once it is ready.
func (h *HealthHandle) SetServing(service string, serving bool) {
	status := grpchealth.StatusNotServing
	if serving {
		status = grpchealth.StatusServing
	}
	h.checker.SetStatus(service, status)
}

// Shutdown marks every service NOT_SERVING, for a graceful drain.
func (h *HealthHandle) Shutdown() {
	h.checker.SetStatus("", grpchealth.StatusNotServing)
}

// Register mounts the health service. It matches [Register], so it composes
// with [Server.NewServeMux].
func (h *HealthHandle) Register(options ...connect.HandlerOption) (string, http.Handler) {
	return grpchealth.NewHandler(h.checker, options...)
}
