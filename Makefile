# Builds Best Encryption Bot from macOS for Linux (servers),
# macOS and Windows.
#
# Requirements on the macOS build machine:
#   * Go 1.24+
#   * Xcode Command Line Tools (clang/clang++, lipo):   xcode-select --install
#   * Zig (C/C++ cross compiler) for Linux:              brew install zig
#   * MinGW-w64 for Windows:                              brew install mingw-w64
#
# Targets:
#   make            Linux x64 + arm64, macOS universal, Windows x64
#   make linux      static Linux binaries (musl) - run on any distro/VPS
#   make macos      macOS universal binary (Apple Silicon + Intel)
#   make windows    Windows x64 .exe (statically linked)
#   make native     plain build for the current machine
#   make docker     Docker image for the current architecture
#   make docker-multiarch IMAGE=<registry>/bestencryptionbot
#                   push a linux/amd64 + linux/arm64 image (docker buildx)
#   make vet        static checks for the host platform
#   make clean      remove build output
#
# Run (example):
#   TELEGRAM_BOT_TOKEN=123:abc ./dist/linux-amd64/bestencryptionbot

APP        := bestencryptionbot
PKG        := ./cmd/bestencryptionbot
DIST       := dist
GOFLAGS    := -trimpath
LDFLAGS    := -s -w

# Pure-Go DNS / user lookup for static Linux binaries (no libc resolver files).
LINUX_TAGS := -tags netgo,osusergo

IMAGE      ?= bestencryptionbot
PLATFORMS  := linux/amd64,linux/arm64

MACOS_MIN  := 11.0
MAC_CC     := clang
MAC_CXX    := clang++

WIN_CC     := x86_64-w64-mingw32-gcc
WIN_CXX    := x86_64-w64-mingw32-g++

ZIG        := zig

.PHONY: all linux macos windows native linux-amd64 linux-arm64 darwin-arm64 \
	darwin-amd64 windows-amd64 docker docker-multiarch deps vet clean \
	check-zig check-mingw

all: linux macos windows

docker:
	docker build -t $(IMAGE) .

docker-multiarch:
	docker buildx build --platform $(PLATFORMS) -t $(IMAGE) --push .

linux: linux-amd64 linux-arm64

linux-amd64: check-zig
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 \
	CC="$(ZIG) cc -target x86_64-linux-musl" CXX="$(ZIG) c++ -target x86_64-linux-musl" \
	go build $(GOFLAGS) $(LINUX_TAGS) -ldflags "$(LDFLAGS) -extldflags=-static" -o $(DIST)/linux-amd64/$(APP) $(PKG)
	@echo "Linux x64 binary: $(DIST)/linux-amd64/$(APP)"

linux-arm64: check-zig
	CGO_ENABLED=1 GOOS=linux GOARCH=arm64 \
	CC="$(ZIG) cc -target aarch64-linux-musl" CXX="$(ZIG) c++ -target aarch64-linux-musl" \
	go build $(GOFLAGS) $(LINUX_TAGS) -ldflags "$(LDFLAGS) -extldflags=-static" -o $(DIST)/linux-arm64/$(APP) $(PKG)
	@echo "Linux arm64 binary: $(DIST)/linux-arm64/$(APP)"

macos: darwin-arm64 darwin-amd64
	@mkdir -p $(DIST)/macos
	lipo -create -output $(DIST)/macos/$(APP) \
		$(DIST)/darwin-arm64/$(APP) \
		$(DIST)/darwin-amd64/$(APP)
	@echo "macOS universal binary: $(DIST)/macos/$(APP)"

darwin-arm64:
	CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 \
	CC="$(MAC_CC) -arch arm64 -mmacosx-version-min=$(MACOS_MIN)" \
	CXX="$(MAC_CXX) -arch arm64 -mmacosx-version-min=$(MACOS_MIN)" \
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(DIST)/darwin-arm64/$(APP) $(PKG)

darwin-amd64:
	CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 \
	CC="$(MAC_CC) -arch x86_64 -mmacosx-version-min=$(MACOS_MIN)" \
	CXX="$(MAC_CXX) -arch x86_64 -mmacosx-version-min=$(MACOS_MIN)" \
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(DIST)/darwin-amd64/$(APP) $(PKG)

windows: windows-amd64

windows-amd64: check-mingw
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 \
	CC="$(WIN_CC)" CXX="$(WIN_CXX)" \
	go build $(GOFLAGS) -ldflags "$(LDFLAGS) -extldflags=-static" -o $(DIST)/windows-amd64/$(APP).exe $(PKG)
	@echo "Windows binary: $(DIST)/windows-amd64/$(APP).exe"

# Build on the current machine with its default C/C++ compiler
# (on a Linux server: apt install build-essential).
native:
	CGO_ENABLED=1 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(DIST)/native/$(APP) $(PKG)

check-zig:
	@command -v $(ZIG) >/dev/null 2>&1 || { \
		echo "error: $(ZIG) not found. Install it with: brew install zig"; exit 1; }

check-mingw:
	@command -v $(WIN_CXX) >/dev/null 2>&1 || { \
		echo "error: $(WIN_CXX) not found. Install it with: brew install mingw-w64"; exit 1; }

deps:
	go mod tidy

vet:
	go vet ./...

clean:
	rm -rf $(DIST)
