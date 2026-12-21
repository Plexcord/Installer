.PHONY: all clean build test help

PLATFORM 	?= $(shell go env GOOS)
ARCH		?= $(shell go env GOARCH)

VERSION 	?= $(shell git describe --tags --abbrev=0)
HASH 		:= $(shell git rev-parse --short HEAD | xargs)

# "Developer ID Application: <name> (<team-id>)" or "-"
IDENTITY 	?= -

CLI 		?= 0
DMG 		?= 0

LDFLAGS 	?= -s -w -X 'plexcordinstaller/buildinfo.InstallerGitHash=$(HASH)' -X 'plexcordinstaller/buildinfo.InstallerTag=$(VERSION)'
TAGS    	?= static
POSTFIX 	:=

# the GUI uses giu (cgo), the CLI is pure Go
ifeq ($(CLI),1)
TAGS 		+= cli
POSTFIX 	:= Cli
export CGO_ENABLED := 0
else
export CGO_ENABLED := 1
ifeq ($(PLATFORM),windows)
LDFLAGS 	+= -H=windowsgui -extldflags=-static
endif
endif

# macOS specific
MACOS_ARCHS := $(ARCH)
ifeq ($(ARCH),universal)
MACOS_ARCHS := amd64 arm64
endif

all: build

build:
	mkdir -p build

ifeq ($(PLATFORM),darwin)
	for arch in $(MACOS_ARCHS); do \
		GOOS=$(PLATFORM) \
		GOARCH=$$arch \
		go build \
			-v \
			-tags "$(TAGS)" \
			-ldflags "$(LDFLAGS)" \
			-o build/installer-$$arch; \
	done
ifeq ($(ARCH),universal)
	lipo -create \
		build/installer-amd64 \
		build/installer-arm64 \
		-output build/installer-universal
	rm build/installer-amd64 build/installer-arm64
endif # ARCH
ifeq ($(CLI),1)
	mv build/installer-$(ARCH) build/PlexcordInstallerCli-$(PLATFORM)
else # CLI
	rm -rf build/PlexcordInstaller.app
	cp -R macos/PlexcordInstaller.app build/PlexcordInstaller.app
	/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $(VERSION)" build/PlexcordInstaller.app/Contents/Info.plist
	/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $(HASH)" build/PlexcordInstaller.app/Contents/Info.plist
ifeq ($(ARCH),universal)
	mv build/installer-universal build/PlexcordInstaller.app/Contents/MacOS/PlexcordInstaller
else
	mv build/installer-$(ARCH) build/PlexcordInstaller.app/Contents/MacOS/PlexcordInstaller
endif # ARCH
	codesign --deep --force --options runtime --sign "$(IDENTITY)" build/PlexcordInstaller.app
ifeq ($(DMG),1)
ifeq ($(shell command -v create-dmg 2>/dev/null),)
	$(error create-dmg is not installed)
endif
	rm -f build/PlexcordInstaller.dmg
	create-dmg \
		--volname "Plexcord Installer" \
		--volicon macos/dmg.icns \
		--window-pos 200 120 \
		--window-size 510 340 \
		--icon-size 100 \
		--icon PlexcordInstaller.app 160 155 \
		--hide-extension PlexcordInstaller.app \
		--app-drop-link 350 155 \
		build/PlexcordInstaller.dmg \
		build/PlexcordInstaller.app
endif # DMG
endif # CLI

else ifeq ($(PLATFORM),windows) # PLATFORM
	go-winres make --product-version "git-tag"
	GOOS=$(PLATFORM) GOARCH=$(ARCH) \
		go build -v -tags "$(TAGS)" \
		-ldflags "$(LDFLAGS)" \
		-o build/PlexcordInstaller$(POSTFIX).exe

else # PLATFORM
	GOOS=$(PLATFORM) GOARCH=$(ARCH) go build \
		-v \
		-tags "$(TAGS)" \
		-ldflags "$(LDFLAGS)" \
		-o build/PlexcordInstaller$(POSTFIX)-$(PLATFORM)
	chmod +x build/PlexcordInstaller$(POSTFIX)-$(PLATFORM)
endif

GO_FILE_TEMPLATE := $(foreach group,GoFiles CgoFiles,\
	{{range .$(group)}}"{{$$.Dir}}/{{.}}" {{end}})

test: SHELL := bash
test: .SHELLFLAGS := -o pipefail -c
test: export GOOS := $(PLATFORM)
test: export GOARCH := $(ARCH)
test: export GOFLAGS := $(GOFLAGS) "-tags=$(TAGS)"
test:
	@go vet ./...
	@go list -f '$(GO_FILE_TEMPLATE)' ./... | \
		xargs gopls check -severity=hint | \
		sed "s|^$$PWD/||"

clean:
	rm -rf build

help:
	@printf '%s\n' \
		'Usage: make [target] [OPTIONS]' \
		'' \
		'Targets:' \
		'  help     Show this help page' \
		'  build    Build the installer (default target)' \
		'  test     Run go vet and gopls checks (including hints)' \
		'  clean    Remove build artifacts' \
		'' \
		'Options:' \
		'  CLI=1       Build the CLI instead of the default GUI' \
		'  DMG=1       Build DMG for macOS' \
		'  PLATFORM=<os>    Target platform (darwin, windows, linux)' \
		'  ARCH=<arch>      Target architecture (amd64, arm64, 386, universal (macOS only))' \
		'  IDENTITY=<id>    Code signing identity for macOS (default: -)' \
		'  VERSION=<ver>    Version string (default: latest git tag)' \
		'' \
		'Examples:' \
		'  make clean' \
		'  make PLATFORM=darwin ARCH=universal' \
		'  make PLATFORM=linux ARCH=amd64' \
		'  make CLI=1 VERSION="1.0.0"'
