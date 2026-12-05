VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)

.PHONY: build web test run demo clean

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/proofpost ./cmd/proofpost

web:
	cd dashboard && npm ci && npm run build

test:
	go test -race ./...

run: build
	./bin/proofpost serve

demo: build
	test -f demo-data/proofpost.db || PROOFPOST_DATA=demo-data ./bin/proofpost demo
	PROOFPOST_DATA=demo-data ./bin/proofpost serve

clean:
	rm -rf bin dashboard/.output dashboard/.nuxt
	find web/dist -mindepth 1 ! -name .gitkeep -delete
