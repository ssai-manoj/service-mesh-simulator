.PHONY: proto build run run-chaos clean test

proto:
	protoc --go_out=. --go_opt=module=github.com/saimanojdogiparthi/mesh-sim \
		--go-grpc_out=. --go-grpc_opt=module=github.com/saimanojdogiparthi/mesh-sim \
		proto/mesh.proto

build: proto
	go build -o bin/meshsim ./cmd/meshsim

run: build
	./bin/meshsim -config configs/default.yaml

run-chaos: build
	./bin/meshsim -config configs/default.yaml -chaos configs/chaos_scenarios.yaml

clean:
	rm -rf bin/

test:
	go test ./...
