package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadVerifiedUpdateRequiresMatchingChecksum(t *testing.T) {
	const asset = "dbterm-linux-amd64"
	const payload = "downloaded bytes"
	digest := sha256.Sum256([]byte(payload))
	for _, test := range []struct {
		name, checksums, wantError string
	}{
		{name: "valid", checksums: fmt.Sprintf("%x  %s\n", digest, asset)},
		{name: "unavailable", wantError: "download checksums.txt"},
		{name: "missing entry", checksums: fmt.Sprintf("%x  other-asset\n", digest), wantError: "does not contain"},
		{name: "wrong digest", checksums: fmt.Sprintf("%064x  %s\n", 0, asset), wantError: "checksum mismatch"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/"+asset:
					fmt.Fprint(w, payload)
				case r.URL.Path == "/checksums.txt" && test.checksums != "":
					fmt.Fprint(w, test.checksums)
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)
			dir := t.TempDir()
			path, err := downloadVerifiedUpdate(server.URL, asset, dir)
			if test.wantError != "" {
				if path != "" || err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("unverified update returned path %q, error %v", path, err)
				}
			} else if err != nil || path != filepath.Join(dir, asset) {
				t.Fatalf("valid update returned path %q, error %v", path, err)
			}
		})
	}
}
