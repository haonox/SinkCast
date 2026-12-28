.PHONY: build test vet check clean package

build:
	go build -o bin/sinkcast ./cmd/sinkcast

test:
	go test ./...

vet:
	go vet ./...

check: vet test build
	./bin/sinkcast version

package:
	./scripts/package.sh

clean:
	rm -f bin/sinkcast

.PHONY: model test-asr eval-asr test-live test-interview test-interview-long test-ai

model:
	./scripts/download-model.sh

test-asr:
	SINKCAST_TEST_MODEL="$$(./scripts/download-model.sh --path)" go test -count=1 -v ./internal/asr

eval-asr: model
	SINKCAST_EVAL_MODEL="$$(./scripts/download-model.sh --path)" go test -v -count=1 ./internal/asr -run '^TestInterviewAccuracy$$'

test-live: build
	dbus-run-session -- ./scripts/test-live.sh

test-interview: build
	dbus-run-session -- ./scripts/test-live.sh interview

test-interview-long: build
	dbus-run-session -- ./scripts/test-live.sh long

# Explicitly opt in to a real, billable API test using synthetic questions.
test-ai: build
	dbus-run-session -- ./scripts/test-live.sh ai

.PHONY: eval-ai
eval-ai: model
	SINKCAST_EVAL_AI="$$(./scripts/download-model.sh --path)" go test -v -count=1 ./internal/asr -run '^TestCorrectionAccuracy$$'

.PHONY: test-turns
test-turns: model
	SINKCAST_TEST_MODEL="$$(./scripts/download-model.sh --path)" go test -v -count=1 ./internal/pipeline -run '^TestInterviewSegmentation$$'

.PHONY: test-context
test-context:
	SINKCAST_TEST_CONTEXT=1 go test -v -count=1 ./internal/deepseek -run '^TestInterviewContext$$'

.PHONY: test-answer
# Real API calls in a temporary workspace with synthetic interview data.
test-answer: build model
	dbus-run-session -- ./scripts/test-live.sh answer

.PHONY: package-windows
package-windows:
	./scripts/package-windows.sh

.PHONY: test-background
test-background: build model
	dbus-run-session -- ./scripts/test-live.sh background
