.PHONY: all build test clean install lint fmt coverage deps build-all release

BINARY_NAME=skint
VERSION=$(patsubst v%,%,$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev"))
LDFLAGS=-ldflags "-s -w -X main.version=${VERSION}"

all: build

build:
	go build ${LDFLAGS} -o ${BINARY_NAME} .

test:
	go test -v ./...

clean:
	rm -rf ${BINARY_NAME} dist
	go clean

install: build
	mkdir -p ~/.local/bin
	cp ${BINARY_NAME} ~/.local/bin/

lint:
	golangci-lint run ./...
	@test -z "$$(gofmt -l -s .)" || { gofmt -l -s .; echo "run 'make fmt'"; exit 1; }

fmt:
	gofmt -w -s .

coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

deps:
	go mod download
	go mod tidy

# Cross-compile the binaries CI releases, with the same names. Keep the platform
# list in sync with .github/workflows/build-and-release.yml and scripts/install.sh.
build-all:
	mkdir -p dist
	GOOS=darwin GOARCH=arm64 go build ${LDFLAGS} -o dist/${BINARY_NAME}-darwin-arm64 .
	GOOS=linux GOARCH=amd64 go build ${LDFLAGS} -o dist/${BINARY_NAME}-linux-amd64 .
	GOOS=linux GOARCH=arm64 go build ${LDFLAGS} -o dist/${BINARY_NAME}-linux-arm64 .

release: build-all
	cd dist && shasum -a 256 ${BINARY_NAME}-* > SHA256SUMS
