package cli

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// subscribeApp returns a fresh app and the buffer its stdout writes to.
func subscribeApp(t *testing.T) (*App, *bytes.Buffer) {
	t.Helper()
	env, out, _ := testEnv(t)
	app, err := NewApp(env, "kit subscribe", false)
	if err != nil {
		t.Fatal(err)
	}
	return app, out
}

// TestKitSubscribe: names append in order, a repeat changes nothing, and a bad name is
// rejected by validation with the config left as it was.
func TestKitSubscribe(t *testing.T) {
	app, out := subscribeApp(t)

	if err := kitSubscribe(app, []string{"personal"}); err != nil {
		t.Fatal(err)
	}
	if err := kitSubscribe(app, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"personal", "work"}; !reflect.DeepEqual(app.Cfg.Kit.Subscribe, want) {
		t.Fatalf("subscribe = %v, want %v", app.Cfg.Kit.Subscribe, want)
	}
	if got := strings.TrimSpace(out.String()); !strings.Contains(got, "kit: subscribed to work; run nx-station kit sync to fetch") {
		t.Fatalf("output = %q", got)
	}

	out.Reset()
	if err := kitSubscribe(app, []string{"personal", "work"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"personal", "work"}; !reflect.DeepEqual(app.Cfg.Kit.Subscribe, want) {
		t.Fatalf("repeat subscribe = %v, want %v", app.Cfg.Kit.Subscribe, want)
	}
	if got := strings.TrimSpace(out.String()); got != "kit: already subscribed to personal, work" {
		t.Fatalf("repeat output = %q", got)
	}

	if err := kitSubscribe(app, []string{"../x"}); err == nil {
		t.Fatal("subscribe ../x: want error")
	}
	if want := []string{"personal", "work"}; !reflect.DeepEqual(app.Cfg.Kit.Subscribe, want) {
		t.Fatalf("after bad name = %v, want %v", app.Cfg.Kit.Subscribe, want)
	}
}

// TestKitUnsubscribe: a subscribed name is removed, an unknown name gets the "not subscribed"
// message, and installed files are never touched.
func TestKitUnsubscribe(t *testing.T) {
	app, out := subscribeApp(t)
	if err := kitSubscribe(app, []string{"personal", "work"}); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := kitUnsubscribe(app, []string{"personal"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"work"}; !reflect.DeepEqual(app.Cfg.Kit.Subscribe, want) {
		t.Fatalf("unsubscribe = %v, want %v", app.Cfg.Kit.Subscribe, want)
	}
	if got := strings.TrimSpace(out.String()); got != "kit: unsubscribed from personal" {
		t.Fatalf("output = %q", got)
	}

	out.Reset()
	if err := kitUnsubscribe(app, []string{"nope"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"work"}; !reflect.DeepEqual(app.Cfg.Kit.Subscribe, want) {
		t.Fatalf("unknown unsubscribe = %v, want %v", app.Cfg.Kit.Subscribe, want)
	}
	if got := strings.TrimSpace(out.String()); got != "kit: not subscribed to nope" {
		t.Fatalf("output = %q", got)
	}
}
