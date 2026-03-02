.PHONY: all build web clean install dev test

# Default target
all: build

# Build the complete application (web + go + audit helper)
build: web
	go build -o conductor ./cmd/conductor
	go build -o audit-helper ./cmd/audit-helper

# Build only the web dashboard
web:
	cd web && npm install && npm run build

# Clean build artifacts
clean:
	rm -f conductor audit-helper
	rm -rf web/dist web/node_modules

# Install binaries to GOPATH/bin
install: build
	go install ./cmd/conductor
	go install ./cmd/audit-helper

# Run in development mode (web dev server + go backend)
dev:
	@echo "Starting development servers..."
	@echo "Dashboard: http://localhost:5173 (Vite dev server)"
	@echo "API: http://localhost:18080"
	@cd web && npm run dev &
	@go run ./cmd/conductor dashboard

# Run tests
test:
	go test -v ./...

# Run the dashboard
dashboard: build
	./conductor dashboard

# Run with claude wrapper
run-claude: build
	./conductor run claude

# Format code
fmt:
	go fmt ./...
	cd web && npm run lint --fix 2>/dev/null || true

# Check for issues
lint:
	go vet ./...
	cd web && npm run lint 2>/dev/null || true
