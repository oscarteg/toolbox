BINARY  := toolbox
INSTALL_DIR ?= $(HOME)/bin
PKG     := ./cmd/toolbox

.PHONY: build install test lint fmt clean

## build: compile the toolbox binary into ./bin
build:
	@mkdir -p bin
	go build -o bin/$(BINARY) $(PKG)

## install: build and install the binary to $(INSTALL_DIR) (default ~/bin)
install:
	@mkdir -p $(INSTALL_DIR)
	go build -o $(INSTALL_DIR)/$(BINARY) $(PKG)
	@echo "installed $(BINARY) -> $(INSTALL_DIR)/$(BINARY)"

## test: run the test suite with the race detector
test:
	go test -race -count=1 ./...

## fmt: format all Go sources
fmt:
	gofmt -w .

## lint: vet the module
lint:
	go vet ./...

## clean: remove build artifacts
clean:
	rm -rf bin
