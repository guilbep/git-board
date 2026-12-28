package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/obs"
)

// AsksAtOnce is how many repositories are asked for their refs at once.
const AsksAtOnce = 16

// errRefs is an answer that is not git's protocol 2: git itself is asked then.
var errRefs = errors.New("no list of refs")

func newAsks() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost, t.IdleConnTimeout = AsksAtOnce, 10*time.Second
	return &http.Client{Timeout: 20 * time.Second, Transport: obs.Transport(t),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Refs names the state of the refs under the prefixes of the repository at
// path, and how many there are: with one request, on a connection that stays
// open for the next repository, where git ls-remote makes its own and asks
// twice. It speaks git's protocol 2 (ls-refs). A server or a network that
// this doesn't work with is no fault: the caller asks with git, which has the
// person's proxy and certificates, and says what is wrong.
func (o *Organization) Refs(ctx context.Context, path string, prefixes ...string) (state string, n int, err error) {
	if o.asks == nil || o.deaf.Load() {
		return "", 0, errRefs
	}
	var body bytes.Buffer
	line := func(s string) { fmt.Fprintf(&body, "%04x%s", len(s)+4, s) }
	line("command=ls-refs\n")
	line("object-format=sha1\n")
	body.WriteString("0001")
	for _, p := range prefixes {
		line("ref-prefix " + p + "\n")
	}
	body.WriteString("0000")
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, CloneURL(o.Place.Host, path)+"/git-upload-pack", &body)
	if err != nil {
		return "", 0, err
	}
	r.Header.Set("Git-Protocol", "version=2")
	r.Header.Set("Content-Type", "application/x-git-upload-pack-request")
	r.Header.Set("Accept", "application/x-git-upload-pack-result")
	r.Header.Set("Authorization", o.basic())
	res, err := o.asks.Do(r)
	if err != nil {
		if ctx.Err() == nil { // it would be waited for at each repository
			o.deaf.Store(true)
		}
		return "", 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("%w: %s", errRefs, res.Status)
	}
	return refsState(res.Body)
}

// refsState reads the answer to its end: a list that was cut names nothing.
func refsState(from io.Reader) (state string, n int, err error) {
	in, sum := bufio.NewReader(from), sha256.New()
	head, text := make([]byte, 4), make([]byte, 1<<16)
	for {
		if _, err := io.ReadFull(in, head); err != nil {
			return "", 0, errRefs
		}
		size, err := strconv.ParseUint(string(head), 16, 16)
		if err != nil {
			return "", 0, errRefs
		}
		if size == 0 {
			_, _ = io.Copy(io.Discard, io.LimitReader(in, 1<<10)) // the connection is used again
			return hex.EncodeToString(sum.Sum(nil)), n, nil
		}
		if size <= 4 {
			return "", 0, errRefs
		}
		line := text[:size-4]
		if _, err := io.ReadFull(in, line); err != nil {
			return "", 0, errRefs
		}
		if id, name, ok := strings.Cut(string(line), " "); !ok || len(id) != 40 || !strings.HasPrefix(name, "refs/") {
			return "", 0, errRefs
		}
		sum.Write(line)
		n++
	}
}

// basic is the login as git over http sends it.
func (o *Organization) basic() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte("oauth2:"+o.o.Token()))
}
