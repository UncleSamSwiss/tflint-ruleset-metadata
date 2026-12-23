default: build

test:
	go test ./...

# End-to-end tests with the real tflint binary (must be on PATH).
e2e:
	# -count=1: the test cache doesn't see changes to the plugin the tests build.
	TFLINT_E2E=1 go test -count=1 ./e2e/...

build:
	go build

install: build
	mkdir -p ~/.tflint.d/plugins
	mv ./tflint-ruleset-metadata ~/.tflint.d/plugins
