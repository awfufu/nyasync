BIN_DIR := ./bin
GO ?= go
GOFLAGS := -trimpath
LDFLAGS := -s -w

.PHONY: all server client clean

all: server client

server:
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -ldflags='$(LDFLAGS)' -o $(BIN_DIR)/nyasyncs ./cmd/nyasyncs

client:
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -ldflags='$(LDFLAGS)' -o $(BIN_DIR)/nyasyncc ./cmd/nyasyncc

clean:
	rm -rf $(BIN_DIR)
