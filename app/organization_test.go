package app

import "testing"

// Silence, 5xx and 429 end a run over many repositories; a no does not.
func TestSilent(t *testing.T) {
	t.Parallel()
	for said, want := range map[string]bool{
		"fatal: unable to access 'https://h/a.git/': The requested URL returned error: 403":                                                 false,
		"remote: Not Found\nfatal: repository 'https://h/a.git/' not found":                                                                 false,
		"fatal: Authentication failed for 'https://h/a.git/'":                                                                               false,
		"fatal: unable to access 'https://h/a.git/': The requested URL returned error: 502":                                                 true,
		"fatal: unable to access 'https://h/a.git/': The requested URL returned error: 429":                                                 true,
		"fatal: unable to access 'https://h/a.git/': Could not resolve host: h":                                                             true,
		"ssh: connect to host h port 22: Connection timed out\nfatal: Could not read from remote repository.\n\nand the repository exists.": true,
	} {
		if silent(said) != want {
			t.Errorf("%q: %v", said, !want)
		}
	}
}
