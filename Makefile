# SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
#
# SPDX-License-Identifier: GPL-3.0-or-later

DESTDIR ?=
prefix ?= /usr/local
bindir ?= $(prefix)/bin
INSTALL ?= install
INSTALL_PROGRAM ?= $(INSTALL)
SHELL = sh

GO ?= $(shell command -v go)
GO_TAGS ?=
GO_LDFLAGS ?=
GO_MAIN_PACKAGE_DIR = ./cmd/bloc
BINARY = bloc

PROJECT_VERSION = 0.1.0-rc.1
PROJECT_GIT_DESCRIBE = $(shell git describe --tags --match 'v*' --long --dirty 2>/dev/null || echo v0.0.0-0-g$(shell git rev-parse --short HEAD 2>/dev/null || echo unknown))
PROJECT_SEMVER = $(shell \
	printf '%s\n' "$(PROJECT_GIT_DESCRIBE)" | \
	sed \
		-e 's/-\([[:digit:]]\+\)-g/+\1\./' \
		-e 's/-dirty$$/\.dirty/' \
		-e 's/+0\.[^\.]\+\.\?/+/' \
		-e 's/^v//' \
		-e 's/+$$//' \
)

GO_VERSION_PACKAGE = github.com/black-desk/bloc/internal/config
_GO_LDFLAGS = -s -w -X '$(GO_VERSION_PACKAGE).Version=v$(PROJECT_SEMVER)'

TEST_BUILD_DIR ?= $(CURDIR)/.test
GO_COVERAGE_PROFILE ?= coverage.txt

.PHONY: all build test install clean

all: build

build:
	CGO_ENABLED=0 $(GO) build -trimpath \
		-ldflags "$(_GO_LDFLAGS) $(GO_LDFLAGS)" \
		-tags "$(GO_TAGS)" \
		-o $(BINARY) $(GO_MAIN_PACKAGE_DIR)

test:
	mkdir -p -- "$(TEST_BUILD_DIR)/covdata"
	rm -rf -- "$(TEST_BUILD_DIR)/covdata"/*
	CGO_ENABLED=0 $(GO) build -cover -coverpkg=./cmd/...,./internal/... -covermode=atomic \
		-ldflags "$(_GO_LDFLAGS) $(GO_LDFLAGS)" \
		-tags "$(GO_TAGS)" \
		-o "$(TEST_BUILD_DIR)/$(BINARY)" $(GO_MAIN_PACKAGE_DIR)
	BLOC_BIN="$(TEST_BUILD_DIR)/$(BINARY)" GOCOVERDIR="$(TEST_BUILD_DIR)/covdata" \
		$(GO) test -v ./test/e2e/...
	$(GO) tool covdata textfmt -i="$(TEST_BUILD_DIR)/covdata" -o="$(GO_COVERAGE_PROFILE)"

install: build
	$(INSTALL) -d "$(DESTDIR)$(bindir)"
	$(INSTALL_PROGRAM) "$(BINARY)" "$(DESTDIR)$(bindir)/$(BINARY)"

clean:
	rm -rf -- "$(BINARY)" "$(TEST_BUILD_DIR)" "$(GO_COVERAGE_PROFILE)"
