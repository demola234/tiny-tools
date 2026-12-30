package control_test

import "testing"

func TestRecording_Endpoints(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML})
	if code, got := f.call(t, "POST", "/__mockmachina/recording", "", nil); code != 409 || got["error"] != "no_backend" {
		t.Errorf("without a backend = %d %v", code, got)
	}
	b := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML, "config.yaml": "version: 1\nproxy: http://backend.example\n"})
	if code, got := b.call(t, "POST", "/__mockmachina/recording", "", nil); code != 200 || got["recording"] != true || got["backend"] != "http://backend.example" {
		t.Errorf("start = %d %v", code, got)
	}
	if code, got := b.call(t, "GET", "/__mockmachina/recordings", "", nil); code != 200 || len(got["recordings"].([]any)) != 0 {
		t.Errorf("list = %d %v", code, got)
	}
	if code, got := b.call(t, "DELETE", "/__mockmachina/recording", "", nil); code != 200 || got["recording"] != false {
		t.Errorf("stop = %d %v", code, got)
	}
}
