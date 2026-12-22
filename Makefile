default: build

test:
	go test ./...

# End-to-end tests with the real tflint binary (must be on PATH).
e2e:
	TFLINT_E2E=1 go test ./e2e/...

build:
	go build

install: build
	mkdir -p ~/.tflint.d/plugins
	mv ./tflint-ruleset-metadata ~/.tflint.d/plugins
