ifeq ($(OS),Windows_NT)
	BINARY := build/main.exe
	RM := rm -f
else
	BINARY := build/main
	RM := rm -f
endif

.PHONY: all
all: build

.PHONY: build
build:
	@go build -o $(BINARY) ./cmd/server/main.go
	@echo "Build successful! Binary saved to $(BINARY)"

.PHONY: test
test:
	go test ./internal/...

.PHONY: migrate
migrate:
	go run cmd/migrate/main.go -cmd=up

.PHONY: migration_down
migration_down:
	go run cmd/migrate/main.go -cmd=down

.PHONY: seeder
seeder:
	go run cmd/seeder/main.go

.PHONY: run
run:
	go run cmd/server/main.go

.PHONY: dev
dev:
	@if command -v air >/dev/null 2>&1; then \
		air; \
	elif [ -x "$(HOME)/go/bin/air" ]; then \
		"$(HOME)/go/bin/air"; \
	else \
		go run cmd/server/main.go; \
	fi

.PHONY: clean
clean:
	$(RM) $(BINARY) momodex.db
