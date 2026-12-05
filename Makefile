# © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
# SPDX-License-Identifier: MIT
#
# Licensed under the MIT License. See LICENSE in the repository root.
# https://ayode.institute

.PHONY: all build fmt vet test check

all: check

build:
	go build -trimpath -o bin/oribi ./cmd/oribi

fmt:
	gofmt -l -w cmd internal

vet:
	go vet ./...

test:
	go test -count=1 ./...

check:
	test -z "$$(gofmt -l . | grep -v '^$$')"
	go vet ./...
	go test -count=1 ./...
