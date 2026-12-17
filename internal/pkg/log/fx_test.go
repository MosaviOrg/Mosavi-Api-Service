package log

import (
	"errors"
	"strings"
	"testing"

	"go.uber.org/fx/fxevent"
)

// fx events go through the service logger: wiring events at DEBUG, failures at ERROR with a sanitised error.
func TestFxLoggerLevelsAndSanitisedErrors(t *testing.T) {
	buf := capture(t, "release", "info", "json")
	l := FxLogger()
	l.LogEvent(&fxevent.Provided{ConstructorName: "infra.NewRedis()", OutputTypeNames: []string{"*infra.Redis"}})
	l.LogEvent(&fxevent.Invoked{FunctionName: "server.Run()", Err: errors.New("connect postgres://" + "apiuser:" + "pw-x9@10.9.8.7:5432/moss failed")})

	got := lines(t, buf)
	var fx []map[string]interface{}
	for _, line := range got {
		if m, _ := line["msg"].(string); strings.HasPrefix(m, "fx: ") {
			fx = append(fx, line)
		}
	}
	if len(fx) != 1 {
		t.Fatalf("want only the failure at info (wiring events are DEBUG), got %d: %s", len(fx), buf.String())
	}
	if fx[0]["level"] != "error" || fx[0]["msg"] != "fx: invoke failed" || fx[0]["function"] != "server.Run()" {
		t.Errorf("failure line = %v", fx[0])
	}
	if e, _ := fx[0]["error"].(string); e == "" || strings.Contains(e, "pw-x9") || strings.Contains(e, "10.9.8.7") {
		t.Errorf("error not sanitised: %q", e)
	}

	debug := capture(t, "release", "debug", "json")
	FxLogger().LogEvent(&fxevent.Provided{ConstructorName: "infra.NewRedis()", OutputTypeNames: []string{"*infra.Redis"}})
	if !strings.Contains(debug.String(), `"msg":"fx: provided"`) || !strings.Contains(debug.String(), `"level":"debug"`) {
		t.Errorf("wiring event missing at debug: %s", debug.String())
	}
}
