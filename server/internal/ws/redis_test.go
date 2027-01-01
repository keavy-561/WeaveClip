package ws

import "testing"

func TestIsFinalRenderPayload(t *testing.T) {
	if !isFinalRenderPayload([]byte(`{"type":"completed","progress":100}`)) {
		t.Fatal("completed should be final")
	}
	if !isFinalRenderPayload([]byte(`{"type":"error","error":"boom"}`)) {
		t.Fatal("error should be final")
	}
	if isFinalRenderPayload([]byte(`{"type":"progress","progress":40}`)) {
		t.Fatal("progress should not be final")
	}
}
