package docker

import (
	"strings"
	"testing"
)

func TestBuildOutputBecomesAPlainLog(t *testing.T) {
	var log strings.Builder
	err := copyBuildOutput(strings.NewReader(`
		{"stream":"Step 1/2 : FROM alpine\n"}
		{"status":"Pulling fs layer","id":"abc"}
		{"status":"Downloading","id":"abc","progress":"[=> ]"}
		{"stream":"\u001b[31mred\u001b[0m\n"}
	`), &log)
	if err != nil {
		t.Fatal(err)
	}
	if got := log.String(); got != "Step 1/2 : FROM alpine\nabc: Pulling fs layer\nred\n" {
		t.Fatalf("log = %q", got)
	}
}

func TestBuildOutputReportsFailure(t *testing.T) {
	var log strings.Builder
	err := copyBuildOutput(strings.NewReader(
		`{"stream":"RUN false\n"}{"errorDetail":{"code":1},"error":"returned a non-zero code: 1"}`), &log)
	if err == nil || err.Error() != "returned a non-zero code: 1" || !strings.Contains(log.String(), "non-zero") {
		t.Fatalf("error = %v, log = %q", err, log.String())
	}
	if err := copyBuildOutput(strings.NewReader(`{"stream":`), &log); err == nil {
		t.Fatal("a cut-off build was reported as finished")
	}
}

func TestTryContainerIsNotALab(t *testing.T) {
	if got := tryName("cyberspace/web:12"); got != "cyberspace-try-12" {
		t.Fatalf("tryName() = %q", got)
	}
	// Containers inherit their image's labels, and the engine deletes
	// managed containers it does not know.
	if labelBuilt == labelManaged {
		t.Fatal("built images would mark their containers as managed labs")
	}
}
