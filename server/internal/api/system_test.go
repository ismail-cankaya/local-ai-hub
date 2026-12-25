package api

import "testing"

func TestResourcesReportsRealMachine(t *testing.T) {
	got := call(t, New(Options{Web: testWeb()}), "GET", "/api/v1/system/resources", "", 200)
	if got["memory"].(map[string]any)["total"].(float64) <= 0 || got["limits"].(map[string]any)["any"].(float64) <= 0 {
		t.Fatalf("%v", got)
	}
	if _, ok := got["gpus"].([]any); !ok {
		t.Fatalf("gpus liste değil: %v", got["gpus"])
	}
}
