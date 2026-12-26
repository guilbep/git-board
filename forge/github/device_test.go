package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// A fake github.com for the device flow: the code, then answers in
// order, pending and slow_down first.
func fakeDevice(t *testing.T, answers ...map[string]any) *httptest.Server {
	t.Helper()
	var polls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/device/code", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("client_id") != "cid" || r.FormValue("scope") != DeviceScopes {
			http.Error(w, "bad request", 400)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"device_code": "dc", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "expires_in": 900, "interval": 0})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("device_code") != "dc" || r.FormValue("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
			http.Error(w, "bad request", 400)
			return
		}
		i := int(polls.Add(1)) - 1
		json.NewEncoder(w).Encode(answers[min(i, len(answers)-1)])
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestDeviceFlow(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	var slept []time.Duration
	quick := func(d *Device) *Device { // the fake answers at once
		slept = nil
		d.sleep = func(ctx context.Context, wait time.Duration) error {
			slept = append(slept, wait)
			return ctx.Err()
		}
		return d
	}
	srv := fakeDevice(t, map[string]any{"error": "authorization_pending"}, map[string]any{"access_token": "gho_x", "token_type": "bearer"})
	d, err := StartDevice(ctx, srv.URL, "cid")
	if err != nil {
		t.Fatal(err)
	}
	if d.UserCode != "ABCD-1234" || d.URL != "https://github.com/login/device" {
		t.Fatalf("device %+v", d)
	}
	if tok, err := quick(d).Wait(ctx); err != nil || tok != "gho_x" {
		t.Fatalf("token %q, %v", tok, err)
	}
	if want := []time.Duration{time.Second, time.Second}; !slices.Equal(slept, want) {
		t.Fatalf("slept %v before each poll, want %v", slept, want)
	}

	srv = fakeDevice(t, map[string]any{"error": "access_denied"})
	d, _ = StartDevice(ctx, srv.URL, "cid")
	if _, err := quick(d).Wait(ctx); !errors.Is(err, ErrDenied) {
		t.Fatalf("denied: %v", err)
	}

	srv = fakeDevice(t, map[string]any{"error": "slow_down", "interval": 0}, map[string]any{"error": "expired_token"})
	d, _ = StartDevice(ctx, srv.URL, "cid")
	if _, err := quick(d).Wait(ctx); !errors.Is(err, ErrExpired) || !slices.Equal(slept, []time.Duration{time.Second, 6 * time.Second}) {
		t.Fatalf("slowed down: slept %v, then %v", slept, err)
	}

	// nobody approved in time, and a wait that ends with its caller
	d, _ = StartDevice(ctx, srv.URL, "cid")
	d.Expires = time.Now()
	if _, err := d.Wait(ctx); !errors.Is(err, ErrExpired) {
		t.Fatalf("past its end: %v", err)
	}
	d, _ = StartDevice(ctx, srv.URL, "cid")
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := d.Wait(gone); !errors.Is(err, context.Canceled) {
		t.Fatalf("its caller gone: %v", err)
	}

	if _, err := StartDevice(ctx, srv.URL, ""); err == nil {
		t.Error("a build with no OAuth App started a flow")
	}
	if _, err := StartDevice(ctx, "https://evil.example.org", "cid"); err == nil {
		t.Error("a flow started on another host")
	}
}
