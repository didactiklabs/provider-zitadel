package redact

import (
	"fmt"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
)

type recorder struct{ lines *[]string }

func (r recorder) Info(msg string, kv ...any)  { *r.lines = append(*r.lines, fmt.Sprint(msg, kv)) }
func (r recorder) Debug(msg string, kv ...any) { r.Info(msg, kv...) }
func (r recorder) WithValues(kv ...any) logging.Logger {
	r.Info("values", kv...)
	return r
}

func TestLogger(t *testing.T) {
	var lines []string
	l := NewLogger(recorder{&lines})
	kv := []any{"name", "x", "instanceDiff", "hunter2"}
	l.Info("a", kv...)
	l.Debug("b", kv...)
	l.WithValues(kv...).WithValues("k", "v").Debug("c", kv...)
	l.Debug("odd", "instanceDiff")
	all := strings.Join(lines, "\n")
	if strings.Contains(all, "hunter2") || strings.Count(all, redacted) != 4 || !strings.Contains(all, "name") {
		t.Errorf("got %s", all)
	}
	if kv[3] != "hunter2" {
		t.Error("the arguments of the caller were changed")
	}
}
