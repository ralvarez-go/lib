module go.ralva.dev/lib/rpc/grpc

go 1.27.3

require (
	go.ralva.dev/lib/errkind v0.7.1
	go.ralva.dev/lib/resilience v0.5.1
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261214173527-5f09e1c32006
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
)

require (
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

retract v0.9.0
