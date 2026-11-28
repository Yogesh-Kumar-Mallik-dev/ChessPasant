package observability

import "testing"

func TestObservabilityRemainingHelpers(t *testing.T) {
	l := NewLogger("test-inst", true)
	l.SetInstanceID("inst-2")
	l.Debug("debug message", map[string]interface{}{"k": "v"})

	m := NewMetricRegistry("test-inst")
	m.SetInstanceID("inst-2")
	m.IncActiveWebSocket()
	m.DecActiveWebSocket()
}
