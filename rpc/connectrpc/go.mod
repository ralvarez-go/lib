module go.ralva.dev/lib/rpc/connectrpc

go 1.27.3

require (
	connectrpc.com/connect v1.21.1
	connectrpc.com/grpchealth v1.5.0
	connectrpc.com/grpcreflect v1.3.1
	github.com/stretchr/testify v1.12.1
	go.ralva.dev/lib/errkind v0.7.0
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261118221215-c8830f628b3f
	google.golang.org/protobuf v1.36.12
)

require go.yaml.in/yaml/v3 v3.0.5 // indirect

retract v0.3.0
