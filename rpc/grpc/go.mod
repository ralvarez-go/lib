module go.ralva.dev/lib/rpc/grpc

go 1.27.3

require (
	go.ralva.dev/lib/errkind v0.7.0
	go.ralva.dev/lib/resilience v0.5.0
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261118221215-c8830f628b3f
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
)

require (
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

retract v0.9.0
