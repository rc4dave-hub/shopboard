.PHONY: test ui build run

test:
	go test ./...

ui:
	cd web && npm ci && npm run build

build: ui
	go build -trimpath -o shopboard ./cmd/shopboard

run:
	SHOPBOARD_DATA=$${SHOPBOARD_DATA:-./data} SHOPBOARD_ADDR=$${SHOPBOARD_ADDR:-:3001} go run ./cmd/shopboard
