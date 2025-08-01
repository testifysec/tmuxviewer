.PHONY: build-wasm build-backend build-all run clean

WASM_DIR = static
WASM_OUT = $(WASM_DIR)/main.wasm

build-wasm:
	@echo "Building WASM frontend..."
	@cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" $(WASM_DIR)/
	GOOS=js GOARCH=wasm go build -o $(WASM_OUT) ./frontend

build-backend:
	@echo "Building backend..."
	go build -o tmuxviewer .

build-all: build-wasm build-backend
	@echo "Build complete!"

run: build-wasm
	@echo "Starting development server..."
	go run main.go

clean:
	rm -f tmuxviewer
	rm -f $(WASM_OUT)
	rm -f $(WASM_DIR)/wasm_exec.js

test:
	go test ./...