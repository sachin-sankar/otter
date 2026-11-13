# Default recipe: list available commands
default:
    @just --list

# Build the otter binary under build/
build:
    @mkdir -p build
    go build -o build/otter .

# Run otter with default target directories (~/Projects, ~/Deck)
run *args:
    go run . {{args}}

# Run unit tests
test:
    go test -v ./...

# Format Go source code
fmt:
    go fmt ./...

# Tidy Go dependencies
tidy:
    go mod tidy

# Clean built binaries
clean:
    rm -rf build/ otter
