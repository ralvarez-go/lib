module go.ralva.dev/lib/rpc/grpc

go 1.27.3

require (
	go.ralva.dev/lib/errkind v0.0.0
	go.ralva.dev/lib/resilience v0.0.0
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261110000943-09e21b237f2c
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
)

require (
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

retract v0.9.0
