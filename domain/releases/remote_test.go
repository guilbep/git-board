package releases

import "testing"

func TestRemoteNameIsNoOption(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"": "origin", "up": "up", "--upload-pack=x": "./--upload-pack=x"} {
		if got := (Config{Remote: in}).RemoteName(); got != want {
			t.Errorf("%q is %q, want %q", in, got, want)
		}
	}
}
