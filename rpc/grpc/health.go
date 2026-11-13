package grpckit

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// HealthHandle flips the serving status of a server's health service. Register
// the service, then mark it NOT_SERVING before a drain and SERVING once
// dependencies are ready.
type HealthHandle struct {
	server *health.Server
}

// RegisterHealth registers the standard gRPC health service on srv and returns
// a handle to control it. The overall server ("") starts SERVING, so a
// container healthcheck that probes "" works immediately.
func RegisterHealth(srv *grpc.Server) *HealthHandle {
	hs := health.NewServer()
	healthpb.RegisterHealthServer(srv, hs)

	return &HealthHandle{server: hs}
}

// SetServingStatus sets one service's status. Pass "" for the overall server.
func (h *HealthHandle) SetServingStatus(service string, status healthpb.HealthCheckResponse_ServingStatus) {
	h.server.SetServingStatus(service, status)
}

// Shutdown marks every service NOT_SERVING, for a graceful drain.
func (h *HealthHandle) Shutdown() {
	h.server.Shutdown()
}
