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
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/benbowdev/benbow/internal/errcode"
	"github.com/benbowdev/benbow/internal/mysql"
	"github.com/benbowdev/benbow/internal/remote"
	"github.com/benbowdev/benbow/internal/store"
)

// A push first learns about the server and saves what it is about to
// replace, so that nothing is lost when it fails half way (2026-12-04: a
// push to an Aruba staging stopped on a collation the server lacked and
// left the database half imported).

// pushBackupsKept is how many push backups are kept per site and remote.
const pushBackupsKept = 5

// remoteFacts is what a push learns about the server before changing it.
type remoteFacts struct {
	// PHP is the server's PHP version; WebPHP says it is the one serving
	// the site (the bridge), not the command line one (SSH).
	PHP    string
	WebPHP bool
	// Known lists which of mysql.CompatNames the database server has (nil:
	// unknown, the dump is sent unchanged).
	Known []string
}

// prepareRemote reads the server's PHP version and database abilities and,
// with dumpTo, saves its database there (gzip). A backup that does not read
// back whole fails.
func (c *Core) prepareRemote(ctx context.Context, srv remote.Server, r store.Remote, dumpTo string) (remoteFacts, error) {
	var facts remoteFacts
	if srv.Transport != remote.SSH {
		err := c.withBridge(ctx, srv, r, func(b remote.Bridge) error {
			info, err := b.Info(ctx)
			if err != nil {
				return err
			}
			facts = remoteFacts{PHP: info.PHP, WebPHP: true, Known: info.Known}
			if dumpTo == "" {
				return nil
			}
			return writeBackup(dumpTo, func(w io.Writer) error { return b.Dump(ctx, w) }, false)
		})
		return facts, err
	}
	var out bytes.Buffer
	if err := srv.Run(ctx, "php -r 'echo PHP_VERSION;'", nil, &out); err == nil {
		facts.PHP = strings.TrimSpace(out.String())
	}
	facts.Known = sshKnownNames(ctx, srv, r)
	if dumpTo == "" {
		return facts, nil
	}
	return facts, writeBackup(dumpTo, func(w io.Writer) error { return sshDump(ctx, srv, r, w) }, true)
}

// writeBackup writes a dump to path through fn (already gzip unless
// compress), then reads it back to the end: a cut-off gzip fails its CRC.
func writeBackup(path string, fn func(io.Writer) error, compress bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	var w io.Writer = f
	var zw *gzip.Writer
	if compress {
		zw = gzip.NewWriter(f)
		w = zw
	}
	err = fn(w)
	if zw != nil {
		if cerr := zw.Close(); err == nil {
			err = cerr
		}
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("save the remote database before pushing: %w", err)
	}
	return checkGzip(path)
}

func checkGzip(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err == nil {
		_, err = io.Copy(io.Discard, zr)
	}
	if err != nil {
		return errcode.New(errcode.Service, fmt.Errorf("the saved remote database %s is incomplete: %w", path, err))
	}
	return nil
}

// sshHasWP says whether the server has wp-cli and the project is WordPress.
func sshHasWP(ctx context.Context, srv remote.Server, r store.Remote) bool {
	var probe bytes.Buffer
	_ = srv.Run(ctx, "cd "+remote.Quote(r.Path)+" && test -f wp-config.php -o -f ../wp-config.php && command -v wp", nil, &probe)
	return strings.TrimSpace(probe.String()) != ""
}

// sshKnownNames asks the remote database server which of
// mysql.CompatNames it has (nil when it cannot be asked).
func sshKnownNames(ctx context.Context, srv remote.Server, r store.Remote) []string {
	sql := "SHOW COLLATION WHERE Collation IN ('utf8mb4_0900_ai_ci', 'utf8mb4_unicode_520_ci'); SHOW CHARACTER SET WHERE Charset IN ('utf8mb3', 'utf8mb4');"
	var out bytes.Buffer
	if sshHasWP(ctx, srv, r) {
		if err := srv.Run(ctx, "cd "+remote.Quote(r.Path)+" && wp db query "+remote.Quote(sql)+" --skip-column-names", nil, &out); err != nil {
			return nil
		}
	} else {
		creds, db, err := remoteDBSettings(ctx, srv, r)
		if err != nil {
			return nil
		}
		if err := srv.Run(ctx, "mysql --defaults-extra-file=/dev/stdin -N -e "+remote.Quote(sql)+" "+remote.Quote(db), strings.NewReader(remoteClientOptions(creds)), &out); err != nil {
			return nil
		}
	}
	var known []string
	for _, l := range strings.Split(out.String(), "\n") {
		if f := strings.Fields(l); len(f) > 0 {
			known = append(known, f[0])
		}
	}
	return known
}

// phpOlder says whether version (8.1.34) is older than minor (8.2).
func phpOlder(version, minor string) bool {
	num := func(s string) (int, int, bool) {
		parts := strings.SplitN(s, ".", 3)
		if len(parts) < 2 {
			return 0, 0, false
		}
		maj, err1 := strconv.Atoi(parts[0])
		mi, err2 := strconv.Atoi(strings.TrimRightFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
		return maj, mi, err1 == nil && err2 == nil
	}
	vMaj, vMin, ok1 := num(version)
	mMaj, mMin, ok2 := num(minor)
	if !ok1 || !ok2 {
		return false
	}
	return vMaj < mMaj || (vMaj == mMaj && vMin < mMin)
}

// pushBackupDir is a new folder for one push's backup, inside the site's
// backups; older push backups of the same remote beyond pushBackupsKept
// are deleted.
func (c *Core) pushBackupDir(site, remoteName string) string {
	base := c.backupDir(site)
	prefix := "push-" + remoteName + "-"
	if entries, err := os.ReadDir(base); err == nil {
		var old []string
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
				old = append(old, e.Name())
			}
		}
		slices.Sort(old)
		for len(old) >= pushBackupsKept {
			_ = os.RemoveAll(filepath.Join(base, old[0]))
			old = old[1:]
		}
	}
	return filepath.Join(base, prefix+time.Now().Format("20060102-150405"))
}

// sendRemoteDB loads SQL into the remote site's database: without
// CREATE DATABASE/USE/DEFINER (it goes into whatever database the remote
// site uses) and rewritten for what the server knows (mysql.Compat).
func (c *Core) sendRemoteDB(ctx context.Context, srv remote.Server, r store.Remote, raw io.Reader, known []string) error {
	// Like mysqldump's own header: WordPress tables have zero-date defaults
	// that a strict SQL mode refuses.
	header := strings.NewReader("SET SESSION sql_mode='NO_AUTO_VALUE_ON_ZERO';\nSET NAMES utf8mb4;\nSET FOREIGN_KEY_CHECKS=0;\n")
	cr, cw := io.Pipe()
	go func() { _ = cw.CloseWithError(mysql.Clean(io.MultiReader(header, raw), cw)) }()
	pr, pw := io.Pipe()
	go func() {
		err := mysql.Compat(cr, pw, known)
		_ = pw.CloseWithError(err)
		_ = cr.CloseWithError(err)
	}()
	if srv.Transport == remote.SSH {
		if sshHasWP(ctx, srv, r) {
			return srv.Run(ctx, "cd "+remote.Quote(r.Path)+" && wp db import - --quiet", pr, io.Discard)
		}
		creds, db, err := remoteDBSettings(ctx, srv, r)
		if err != nil {
			return err
		}
		// Credentials go through a private file that is removed at once:
		// stdin carries the SQL.
		cnf := "$HOME/.benbow-push-" + time.Now().Format("150405") + ".cnf"
		if err := srv.Run(ctx, "umask 077 && cat > "+cnf, strings.NewReader(remoteClientOptions(creds)), io.Discard); err != nil {
			return err
		}
		return srv.Run(ctx, "mysql --defaults-extra-file="+cnf+" "+remote.Quote(db)+"; rc=$?; rm -f "+cnf+"; exit $rc", pr, io.Discard)
	}
	// The bridge wants the size first (hosts' FastCGI setups want a
	// Content-Length): compress to a private file.
	gf, err := os.CreateTemp(c.Layout.Tmp, "push-*.sql.gz")
	if err != nil {
		return fmt.Errorf("create a temporary file: %w", err)
	}
	gzPath := gf.Name()
	defer os.Remove(gzPath)
	zw := gzip.NewWriter(gf)
	_, err = io.Copy(zw, pr)
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := gf.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("compress the database: %w", err)
	}
	return c.withBridge(ctx, srv, r, func(b remote.Bridge) error {
		f, err := os.Open(gzPath)
		if err != nil {
			return fmt.Errorf("open %s: %w", gzPath, err)
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return fmt.Errorf("stat %s: %w", gzPath, err)
		}
		return b.Import(ctx, f, fi.Size())
	})
}

// restoreRemoteDB loads a push backup back into the remote database.
func (c *Core) restoreRemoteDB(ctx context.Context, srv remote.Server, r store.Remote, backup string, known []string) error {
	f, err := os.Open(backup)
	if err != nil {
		return fmt.Errorf("open %s: %w", backup, err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("read %s: %w", backup, err)
	}
	return c.sendRemoteDB(ctx, srv, r, zr, known)
}

// sshBackupFiles copies the files of remoteDir listed in rels that exist
// on the server into dst, before rsync replaces them (tar over ssh: no
// rsync --files-from, which macOS's openrsync lacks).
func sshBackupFiles(ctx context.Context, srv remote.Server, remoteDir string, rels []string, dst string) error {
	if len(rels) == 0 {
		return nil
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	list := strings.Join(rels, "\n") + "\n"
	script := "cd " + remote.Quote(remoteDir) + " && while IFS= read -r f; do [ -f \"$f\" ] && printf '%s\\n' \"$f\"; done | tar -cf - -T -"
	pr, pw := io.Pipe()
	untar := exec.CommandContext(ctx, "/usr/bin/tar", "-xf", "-", "-C", dst)
	untar.Stdin = pr
	var stderr bytes.Buffer
	untar.Stderr = &stderr
	if err := untar.Start(); err != nil {
		return fmt.Errorf("start tar: %w", err)
	}
	runErr := srv.Run(ctx, script, strings.NewReader(list), pw)
	_ = pw.CloseWithError(runErr)
	waitErr := untar.Wait()
	if runErr != nil {
		return fmt.Errorf("save the files about to be replaced: %w", runErr)
	}
	if waitErr != nil {
		return fmt.Errorf("save the files about to be replaced: %w: %s", waitErr, strings.TrimSpace(stderr.String()))
	}
	return nil
}
