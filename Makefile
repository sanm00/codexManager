GO ?= go
VERSION ?= 0.2.0
PREFIX ?= $(HOME)/.local
LDFLAGS = -s -w -X github.com/sanm00/codexManager/internal/cxm.Version=$(VERSION)
PLATFORMS := darwin/arm64 darwin/amd64 linux/arm64 linux/amd64
DIST_FILES := $(addprefix cxm-,$(subst /,-,$(PLATFORMS))) THIRD_PARTY_NOTICES.txt

.PHONY: all build fmt fmt-check modules scripts-check test vet integration check install dist clean
all: build
build:
	mkdir -p bin
	$(GO) build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o bin/cxm ./cmd/cxm
fmt:
	gofmt -w cmd internal
fmt-check:
	@files=$$(gofmt -l cmd internal) || exit 1; \
	if [ -n "$$files" ]; then printf 'Run make fmt to format:\n%s\n' "$$files"; exit 1; fi
modules:
	$(GO) mod tidy -diff
	$(GO) mod verify
scripts-check:
	@for script in dev.sh scripts/*.sh; do bash -n "$$script" || exit 1; done
test:
	$(GO) test -race ./...
vet:
	$(GO) vet ./...
integration: build
	bash scripts/integration.sh "$(CURDIR)/bin/cxm"
	python3 scripts/api_test.py "$(CURDIR)/bin/cxm"
check: fmt-check scripts-check modules test vet integration
install: build
	install -d "$(DESTDIR)$(PREFIX)/bin"
	install -m 755 bin/cxm "$(DESTDIR)$(PREFIX)/bin/cxm"
dist:
	mkdir -p dist
	rm -f dist/SHA256SUMS
	for platform in $(PLATFORMS); do \
	  os=$${platform%/*}; arch=$${platform#*/}; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o dist/cxm-$$os-$$arch ./cmd/cxm || exit 1; \
	done
	GO="$(GO)" bash scripts/notices.sh $(PLATFORMS) > dist/THIRD_PARTY_NOTICES.txt
	cd dist && if command -v sha256sum >/dev/null; then sha256sum $(DIST_FILES); \
	else shasum -a 256 $(DIST_FILES); fi > SHA256SUMS
clean:
	rm -rf bin dist
