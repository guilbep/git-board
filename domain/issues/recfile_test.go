package issues

import (
	"bytes"
	"reflect"
	"testing"

	bsync "github.com/guilbep/git-board/sync"
)

// A kept file reads back as it was written; one truncated or with any
// byte changed reads back the same or says errBadKept, never panics.
func TestKeptFileCorrupt(t *testing.T) {
	t.Parallel()
	rec := func(issue, url string, seen, posted map[string]string) bsync.Record {
		return bsync.Record{LinkData: bsync.LinkData{Issue: issue, ForgeID: url, Number: "7", URL: url}, Forge: "f1", Seen: seen, Posted: posted}
	}
	recs := map[string][]bsync.Record{
		"aaa": {rec("aaa", "https://github.com/o/r/issues/7", map[string]string{"body": "hi", "title": "T"}, nil)},
		"bbb": {rec("bbb", "https://gitlab.x/o/r/-/issues/7", map[string]string{}, map[string]string{"c1": "9"}),
			rec("bbb", "https://github.com/o/r/issues/8", map[string]string{"labels": "a\nb"}, nil)},
		"ccc": {},
	}
	const sum = "s1 v1\n"
	data := encodeKept(sum, recs)
	// read is every record the file gives, whole and links, or an error
	read := func(b []byte) (full, links map[string][]bsync.Record, repo string, err error) {
		k, err := openKept(bytes.NewReader(b), int64(len(b)), sum)
		if err != nil {
			return nil, nil, "", err
		}
		if full, err = k.all(); err != nil {
			return nil, nil, "", err
		}
		links, err = k.links()
		return full, links, k.repo, err
	}
	full, links, repo, err := read(data)
	if err != nil || !reflect.DeepEqual(full, recs) || repo != "o/r" {
		t.Fatalf("read back: %v, repo %q\n%v\nwant %v", err, repo, full, recs)
	}
	for id, rs := range links {
		for i, r := range rs {
			if r.Seen != nil || r.Posted != nil || r.LinkData != recs[id][i].LinkData || r.Forge != recs[id][i].Forge {
				t.Fatalf("links %s: %+v", id, r)
			}
		}
	}
	if _, err := openKept(bytes.NewReader(data), int64(len(data)), "other\n"); err == nil {
		t.Fatal("another sum's file read")
	}
	for n := range len(data) {
		if _, _, _, err := read(data[:n]); err == nil {
			t.Fatalf("truncated at %d: read", n)
		}
	}
	for i := range data {
		for _, x := range []byte{0x01, 0x80, 0xff} {
			b := bytes.Clone(data)
			b[i] ^= x
			if f, l, r, err := read(b); err == nil && (!reflect.DeepEqual(f, full) || !reflect.DeepEqual(l, links) || r != repo) {
				t.Fatalf("byte %d ^ %#x: read something else", i, x)
			}
		}
	}
}

func FuzzKeptFile(f *testing.F) {
	f.Add(encodeKept("s", map[string][]bsync.Record{"a": {{LinkData: bsync.LinkData{Issue: "a", URL: "u"}, Seen: map[string]string{"k": "v"}}}}))
	f.Fuzz(func(t *testing.T, b []byte) {
		k, err := openKept(bytes.NewReader(b), int64(len(b)), "s")
		if err != nil {
			return
		}
		k.all()
		k.links()
		k.full("a")
	})
}
