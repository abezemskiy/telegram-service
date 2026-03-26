PROTO_DIR := api/proto
PROTO_FILES := $(shell find $(PROTO_DIR) -name '*.proto')
PROTO_OUT := gen

.PHONY: proto
proto:
	PATH="$(PATH):$(HOME)/go/bin" protoc -I $(PROTO_DIR) \
		--go_out=paths=source_relative:$(PROTO_OUT) \
		--go-grpc_out=paths=source_relative:$(PROTO_OUT) \
		$(PROTO_FILES)
