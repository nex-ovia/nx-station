package kit

import (
	"encoding/json"
	"reflect"
	"testing"
)

func mustCursorDoc(t *testing.T, s string) map[string]any {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return d
}

func mustCursorJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

const cursorForeign = `{"version":1,"hooks":{"beforeSubmitPrompt":[{"command":"a"},{"command":"/x/other scan"}],"afterFileEdit":[{"command":"c","matcher":"Write"}]}}`

func TestCursorScanHooksEmptyDoc(t *testing.T) {
	got := CursorScanHooks(map[string]any{}, "/opt/nx-station")
	want := mustCursorDoc(t, `{"version":1,"hooks":{
		"beforeSubmitPrompt":[{"command":"/opt/nx-station scan","failClosed":true,"timeout":30}],
		"preToolUse":[{"command":"/opt/nx-station scan","matcher":"Shell|Write","failClosed":true,"timeout":30}]}}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("empty doc:\n got %s\nwant %s", mustCursorJSON(t, got), mustCursorJSON(t, want))
	}
}

func TestCursorScanHooksKeepsForeignInOrder(t *testing.T) {
	got := CursorScanHooks(mustCursorDoc(t, cursorForeign), "/bin/nx-station")
	want := mustCursorDoc(t, `{"version":1,"hooks":{
		"beforeSubmitPrompt":[{"command":"a"},{"command":"/x/other scan"},{"command":"/bin/nx-station scan","failClosed":true,"timeout":30}],
		"afterFileEdit":[{"command":"c","matcher":"Write"}],
		"preToolUse":[{"command":"/bin/nx-station scan","matcher":"Shell|Write","failClosed":true,"timeout":30}]}}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("foreign kept:\n got %s\nwant %s", mustCursorJSON(t, got), mustCursorJSON(t, want))
	}
}

func TestCursorScanHooksIdempotent(t *testing.T) {
	doc := mustCursorDoc(t, cursorForeign)
	once := CursorScanHooks(doc, "/bin/nx-station")
	twice := CursorScanHooks(once, "/bin/nx-station")
	if !reflect.DeepEqual(once, twice) {
		t.Fatalf("not idempotent:\n once %s\ntwice %s", mustCursorJSON(t, once), mustCursorJSON(t, twice))
	}
}

func TestCursorScanHooksBinChangeReplaces(t *testing.T) {
	base := mustCursorDoc(t, `{"version":1,"hooks":{
		"beforeSubmitPrompt":[{"command":"a"},{"command":"/old/nx-station scan","failClosed":true,"timeout":30}],
		"preToolUse":[{"command":"/old/nx-station scan","matcher":"Shell|Write","failClosed":true,"timeout":30}]}}`)
	got := CursorScanHooks(base, "/new/nx-station")
	want := mustCursorDoc(t, `{"version":1,"hooks":{
		"beforeSubmitPrompt":[{"command":"a"},{"command":"/new/nx-station scan","failClosed":true,"timeout":30}],
		"preToolUse":[{"command":"/new/nx-station scan","matcher":"Shell|Write","failClosed":true,"timeout":30}]}}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bin change:\n got %s\nwant %s", mustCursorJSON(t, got), mustCursorJSON(t, want))
	}
}

func TestRemoveCursorScanHooksRoundTrip(t *testing.T) {
	foreign := mustCursorDoc(t, cursorForeign)
	got := RemoveCursorScanHooks(CursorScanHooks(foreign, "/bin/nx-station"))
	if !reflect.DeepEqual(got, foreign) {
		t.Fatalf("round trip:\n got %s\nwant %s", mustCursorJSON(t, got), mustCursorJSON(t, foreign))
	}
}

func TestRemoveCursorScanHooksOnlyOursLeavesVersion(t *testing.T) {
	got := RemoveCursorScanHooks(CursorScanHooks(map[string]any{}, "/bin/nx-station"))
	want := map[string]any{"version": float64(1)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("only ours:\n got %s\nwant %s", mustCursorJSON(t, got), mustCursorJSON(t, want))
	}
}

func TestCursorScanHooksDoesNotMutateInput(t *testing.T) {
	doc := mustCursorDoc(t, cursorForeign)
	before := mustCursorJSON(t, doc)
	CursorScanHooks(doc, "/bin/nx-station")
	RemoveCursorScanHooks(doc)
	if after := mustCursorJSON(t, doc); after != before {
		t.Fatalf("input mutated:\nbefore %s\n after %s", before, after)
	}
}
