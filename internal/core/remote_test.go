// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Andrea Casali

package core

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/benbowdev/benbow/internal/errcode"
	"github.com/benbowdev/benbow/internal/remote"
	"github.com/benbowdev/benbow/internal/store"
)

// A host or user starting with "-" would reach ssh as an option
// (-oProxyCommand=… runs a command).
func TestSetRemoteRejectsOptionLikeNames(t *testing.T) {
	ctx := context.Background()
	c := groupsCore(t)
	if err := c.Store.AddSite(ctx, store.Site{Name: "shop", Path: t.TempDir(), PHPMinor: "8.4", Domain: "shop.localhost", Enabled: true, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	base := store.Remote{Site: "shop", Kind: RemoteProduction, Transport: remote.SSH, Host: "example.com", User: "deploy", Path: "/var/www", URL: "https://example.com"}
	tests := []struct {
		name       string
		host, user string
	}{
		{"user option", "example.com", "-oProxyCommand=touch${IFS}x;#"},
		{"host option", "-oProxyCommand=x", "deploy"},
		{"host dash", "-v", "deploy"},
		{"user with @", "example.com", "a@b"},
		{"user with newline", "example.com", "a\nb"},
		{"user with carriage return", "example.com", "a\rb"},
	}
	for _, tt := range tests {
		r := base
		r.Host, r.User = tt.host, tt.user
		if _, err := c.SetRemote(ctx, r, nil); errcode.Code(err) != errcode.InvalidInput {
			t.Errorf("%s: SetRemote = %v, want invalid_input", tt.name, err)
		}
	}
}

// FTP logins travel only in the USER command: hosts like Aruba use
// "123456@aruba.it". A line break would start another FTP command.
func TestSetRemoteFTPUsers(t *testing.T) {
	ctx := context.Background()
	c := groupsCore(t)
	if err := c.Store.AddSite(ctx, store.Site{Name: "shop", Path: t.TempDir(), PHPMinor: "8.4", Domain: "shop.localhost", Enabled: true, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		transport, user string
		ok              bool
	}{
		{remote.FTPS, "3369284@aruba.it", true},
		{remote.FTP, "web@example.com", true},
		{remote.SFTP, "a@b", false},
		{remote.FTPS, "a\r\nDELE x", false},
		{remote.FTP, "a\nb", false},
		{remote.FTPS, "", false},
	}
	for _, tt := range tests {
		r := store.Remote{Site: "shop", Kind: RemoteStaging, Name: "stage", Transport: tt.transport, Host: "ftp.example.com", User: tt.user, Path: "/www", URL: "https://example.com"}
		_, err := c.SetRemote(ctx, r, nil)
		if tt.ok && err != nil {
			t.Errorf("%s %q: SetRemote = %v, want ok", tt.transport, tt.user, err)
		}
		if !tt.ok && errcode.Code(err) != errcode.InvalidInput {
			t.Errorf("%s %q: SetRemote = %v, want invalid_input", tt.transport, tt.user, err)
		}
	}
}

func TestPHPOlder(t *testing.T) {
	for _, tt := range []struct {
		version, minor string
		want           bool
	}{
		{"8.1.34", "8.2", true},
		{"8.2.36", "8.2", false},
		{"8.3.0", "8.2", false},
		{"7.4.33", "8.0", true},
		{"8.10.1", "8.9", false},
		{"8.1.2-1ubuntu2", "8.2", true},
		{"", "8.2", false},
		{"weird", "8.2", false},
	} {
		if got := phpOlder(tt.version, tt.minor); got != tt.want {
			t.Errorf("phpOlder(%q, %q) = %v", tt.version, tt.minor, got)
		}
	}
}

// Push backups of one remote are kept to the newest few.
func TestPushBackupDirPrunes(t *testing.T) {
	c := groupsCore(t)
	c.Layout.Data = t.TempDir()
	base := c.backupDir("shop")
	for i := 0; i < pushBackupsKept+2; i++ {
		if err := os.MkdirAll(filepath.Join(base, fmt.Sprintf("push-stage-20261201-0000%02d", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(base, "push-prod-20261201-000000")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := c.pushBackupDir("shop", "stage")
	if !strings.HasPrefix(filepath.Base(dir), "push-stage-") {
		t.Fatalf("dir = %s", dir)
	}
	left, _ := filepath.Glob(filepath.Join(base, "push-stage-*"))
	if len(left) != pushBackupsKept-1 {
		t.Fatalf("kept %d old backups, want %d (room for the new one): %v", len(left), pushBackupsKept-1, left)
	}
	if _, err := os.Stat(filepath.Join(base, "push-stage-20261201-000000")); err == nil {
		t.Fatal("the oldest backup was kept")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("another remote's backup was removed")
	}
}

// A cut-off backup must not pass for a whole one.
func TestWriteBackupChecksGzip(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.sql.gz")
	if err := writeBackup(ok, func(w io.Writer) error { _, err := io.WriteString(w, "CREATE TABLE a (b int);\n"); return err }, true); err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(dir, "cut.sql.gz")
	err := writeBackup(cut, func(w io.Writer) error {
		var full bytes.Buffer
		zw := gzip.NewWriter(&full)
		_, _ = io.WriteString(zw, strings.Repeat("INSERT INTO a VALUES (1);\n", 1000))
		_ = zw.Close()
		_, err := w.Write(full.Bytes()[:full.Len()/2])
		return err
	}, false)
	if err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("cut backup: %v", err)
	}
}
