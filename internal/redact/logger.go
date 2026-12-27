// Package redact keeps secrets out of the logs.
package redact

import "github.com/crossplane/crossplane-runtime/v2/pkg/logging"

// diffKey is the key under which upjet logs the difference between the desired
// and the actual state of a resource. The difference includes the old and new
// values of all changed arguments, even those marked as sensitive.
const diffKey = "instanceDiff"

const redacted = "REDACTED"

type logger struct{ logging.Logger }

// NewLogger returns a logger that leaves out the values that may contain
// secrets.
func NewLogger(l logging.Logger) logging.Logger { return logger{l} }

func (l logger) Info(msg string, kv ...any)  { l.Logger.Info(msg, clean(kv)...) }
func (l logger) Debug(msg string, kv ...any) { l.Logger.Debug(msg, clean(kv)...) }
func (l logger) WithValues(kv ...any) logging.Logger {
	return logger{l.Logger.WithValues(clean(kv)...)}
}

func clean(kv []any) []any {
	var out []any
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i] != diffKey {
			continue
		}
		if out == nil {
			out = append([]any{}, kv...)
		}
		out[i+1] = redacted
	}
	if out == nil {
		return kv
	}
	return out
}
