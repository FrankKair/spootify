package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeProviders struct {
	info, lyrics bool
}

func (p fakeProviders) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string

	switch {
	case req.URL.Host == "ws.audioscrobbler.com" && p.info:
		body = `{"album":{"wiki":{"summary":"Album summary"}}}`
	case req.URL.Host == "lrclib.net" && p.lyrics:
		body = `{"plainLyrics":"First verse"}`
	default:
		return nil, errors.New("offline")
	}

	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
echo '{"artist":"Artist","album":"Album","title":"Song"}'
`
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", dir)

	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })

	both := fakeProviders{info: true, lyrics: true}

	for _, tt := range []struct {
		name, args, key      string
		available            fakeProviders
		wantCode             int
		wantInfo, wantLyrics bool
	}{
		{"default", "", "key", both, 0, true, true},
		{"both flags", "-lyrics -info", "key", both, 0, true, true},
		{"info only", "-info", "key", both, 0, true, false},
		{"lyrics only", "-lyrics", "key", both, 0, false, true},
		{"missing key", "-info", "", both, 1, false, false},
		{"missing key with lyrics", "", "", both, 0, false, true},
		{"info failed", "", "key", fakeProviders{lyrics: true}, 0, false, true},
		{"lyrics failed", "", "key", fakeProviders{info: true}, 0, true, false},
		{"only request failed", "-lyrics", "key", fakeProviders{}, 1, false, false},
		{"both failed", "", "key", fakeProviders{}, 1, false, false},
		{"unknown flag", "-unknown", "", both, 2, false, false},
		{"unexpected argument", "song", "", both, 2, false, false},
		{"help", "-h", "", both, 0, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("LASTFM_API_KEY", tt.key)
			http.DefaultTransport = tt.available

			var out, diagnostics strings.Builder
			code := run(strings.Fields(tt.args), &out, &diagnostics)

			gotInfo := strings.Contains(out.String(), "Album summary")
			gotLyrics := strings.Contains(out.String(), "First verse")
			if code != tt.wantCode || gotInfo != tt.wantInfo || gotLyrics != tt.wantLyrics {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diagnostics.String())
			}
		})
	}
}

func TestRunSpotifyUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "key")

	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = unexpectedRequest{t}

	var out, diagnostics strings.Builder
	code := run(nil, &out, &diagnostics)

	if code != 1 || out.Len() != 0 || !strings.Contains(diagnostics.String(), "osascript") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diagnostics.String())
	}
}

type unexpectedRequest struct{ t *testing.T }

func (u unexpectedRequest) RoundTrip(req *http.Request) (*http.Response, error) {
	u.t.Errorf("unexpected request to %s", req.URL.Host)

	return nil, errors.New("unexpected request")
}
