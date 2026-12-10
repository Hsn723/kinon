AQUA_VERSION = 2.66.1

PATH := ${HOME}/.local/share/aquaproj-aqua/bin:${BINDIR}:$(PATH)

.PHONY: lint
lint: init-aqua
	pre-commit install
	pre-commit run --all-files

.PHONY: test
test:
	go test -coverprofile cover.out -count=1 -race -p 4 -v ./...

.PHONY: verify
verify:
	go mod download
	go mod verify

.PHONY: init-aqua
init-aqua:
	@if [ ! -x "$(shell command -v aqua)" ]; then \
		go install github.com/aquaproj/aqua/v2/cmd/aqua@v$(AQUA_VERSION) ;\
	fi
	@aqua i -l

.PHONY: update-aqua
update-aqua:
	aqua update
	aqua update-checksum
