// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Andrea Casali

package remote

import (
	"crypto/tls"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/benbowdev/benbow/internal/errcode"
	"github.com/benbowdev/benbow/internal/mysql"
)

func TestSkipper(t *testing.T) {
	skip := Skipper([]string{".git", "node_modules", "*.log", "cache/"})
	for rel, want := range map[string]bool{
		".git": true, "a/node_modules": true, "a/b/debug.log": true, "wp-content/cache": true,
		"wp-content/uploads/2026/x.jpg": false, "cachedir": false,
	} {
		if got := skip(rel); got != want {
			t.Errorf("skip(%s) = %v", rel, got)
		}
	}
}

func TestChanged(t *testing.T) {
	now := time.Now()
	src := Files{"a": {Size: 1, ModTime: now}, "b": {Size: 2, ModTime: now}, "c": {Size: 3, ModTime: now}, "d": {Dir: true}, "e": {Size: 5, ModTime: now}}
	dst := Files{"a": {Size: 1, ModTime: now}, "b": {Size: 9, ModTime: now}, "e": {Size: 5, ModTime: now.Add(-time.Hour)}}
	got := Changed(src, dst)
	slices.Sort(got)
	if strings.Join(got, ",") != "b,c,e" {
		t.Fatalf("changed = %v", got)
	}
}

func TestQuote(t *testing.T) {
	if got := Quote(`/srv/it's here`); got != `'/srv/it'\''s here'` {
		t.Fatalf("Quote = %s", got)
	}
}

func TestBridgeSource(t *testing.T) {
	b, src, err := NewBridge("https://shop.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.File, "benbow-bridge-") || len(b.Token) != 64 || b.URL != "https://shop.example.com/"+b.File {
		t.Fatalf("bridge = %+v", b)
	}
	if !strings.Contains(src, "'"+b.Token+"'") || strings.Contains(src, "BENBOW_TOKEN_VALUE") || strings.Contains(src, "BENBOW_EXPIRES_VALUE") {
		t.Fatal("token or expiry not filled in")
	}
	if !strings.Contains(src, "hash_equals") || !strings.Contains(src, "unlink(__FILE__)") {
		t.Fatal("bridge lacks its checks")
	}
}

// Aruba's FTP server cut uploads short over TLS 1.3 (2026-12-04).
func TestFTPSStaysOnTLS12(t *testing.T) {
	c := ftpsTLS("ftp.example.com")
	if c.MaxVersion != tls.VersionTLS12 || c.MinVersion != tls.VersionTLS12 || c.ServerName != "ftp.example.com" {
		t.Fatalf("tls config = min %x max %x name %q", c.MinVersion, c.MaxVersion, c.ServerName)
	}
}

func TestCheckStored(t *testing.T) {
	if err := checkStored("a.php", 64714, 64714); err != nil {
		t.Fatal(err)
	}
	for _, kept := range []int64{0, 11860} {
		err := checkStored("a.php", 64714, kept)
		if errcode.Code(err) != errcode.Service || !strings.Contains(err.Error(), "cut short") {
			t.Fatalf("kept %d: %v", kept, err)
		}
	}
	cr := &countingReader{r: strings.NewReader("hello")}
	if b, _ := io.ReadAll(cr); string(b) != "hello" || cr.n != 5 {
		t.Fatalf("counted %d", cr.n)
	}
}

// The bridge asks the server about every name Compat needs.
func TestBridgeAsksCompatNames(t *testing.T) {
	for _, n := range mysql.CompatNames {
		if !strings.Contains(bridgePHP, "'"+n+"'") {
			t.Errorf("bridge does not ask about %s", n)
		}
	}
}
