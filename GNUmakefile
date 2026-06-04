BINARY := terraform-provider-harmony
VERSION ?= 0.0.1-dev

default: build

build:
	go build -o $(BINARY)

fmt:
	gofmt -s -w -e .

vet:
	go vet ./...

test:
	go test ./... -count=1

# Acceptance tests hit the LIVE MyHarmony cloud and a real hub.
# NEVER run without a current config backup (MyHarmony export + Concordance snapshot).
testacc:
	TF_ACC=1 go test ./... -v -count=1 -timeout 30m

tidy:
	go mod tidy

.PHONY: default build fmt vet test testacc tidy
