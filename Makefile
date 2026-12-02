# Release builds for zap.
#
# `make bundle` produces one conforming bundle archive per platform, which is
# what install.sh downloads and what `zap install <release-url>` installs.
# Each archive holds <id>/app.toml and <id>/contents/bin/zap, and a .sha256sum
# beside it, so dist/ is a finished release.

APP_ID := io.github.huyng.zap
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.0.0)
PLATFORMS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64
DIST := dist
BUILD := build

# The packer runs on the build host, so it lives outside the per-platform trees
# and is rebuilt whenever the sources change.
PACKER := $(BUILD)/.zap
SOURCES := $(shell find . -name '*.go' -not -path './$(BUILD)/*' -not -path './$(DIST)/*')

.PHONY: all build test bundle release clean

all: build

build:
	go build -trimpath -o zap .

test:
	go vet ./...
	go test ./...

# Zap packs its own releases, so build a host binary to run first.
$(PACKER): $(SOURCES) go.mod
	@mkdir -p $(BUILD)
	go build -trimpath -o $(PACKER) .

bundle: $(PACKER)
	@rm -rf $(DIST)/$(APP_ID)*
	@mkdir -p $(DIST)
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; \
		arch=$${platform#*/}; \
		root=$(BUILD)/$$os-$$arch/$(APP_ID); \
		echo "building $(APP_ID) for $$os/$$arch"; \
		rm -rf $(BUILD)/$$os-$$arch; \
		mkdir -p $$root/contents/bin; \
		GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w" \
			-o $$root/contents/bin/zap . || exit 1; \
		cp app.toml $$root/app.toml; \
		$(PACKER) bundle $$root --out $(DIST) \
			--os $$os --arch $$arch --version $(VERSION) || exit 1; \
	done

release: bundle
	@echo
	@echo "upload these to a GitHub release:"
	@ls -1 $(DIST)/*.tar.gz $(DIST)/*.sha256sum

clean:
	rm -rf $(BUILD) $(DIST) zap
