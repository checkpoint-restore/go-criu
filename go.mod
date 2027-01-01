module github.com/checkpoint-restore/go-criu/v8

go 1.26.0

require (
	github.com/aperturerobotics/protobuf-go-lite v0.20.0
	github.com/pierrec/lz4/v4 v4.2.0
	github.com/spf13/cobra v1.10.2
	golang.org/x/sys v0.51.0
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/aperturerobotics/json-iterator-lite v1.1.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/spf13/pflag v1.0.9 // indirect
)

tool (
	github.com/aperturerobotics/protobuf-go-lite/cmd/protoc-gen-go-lite
	google.golang.org/protobuf/cmd/protoc-gen-go
)
