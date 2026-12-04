// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Andrea Casali

package core

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/benbowdev/benbow/internal/dotenv"
	"github.com/benbowdev/benbow/internal/errcode"
	"github.com/benbowdev/benbow/internal/keychain"
	"github.com/benbowdev/benbow/internal/mysql"
	"github.com/benbowdev/benbow/internal/remote"
	"github.com/benbowdev/benbow/internal/store"
	"github.com/benbowdev/benbow/internal/wpconfig"
)

// Sync with a server: pull a site's database and files from production or
// staging, push them to staging only. A snapshot is taken first. Over SSH
// the database goes through the server's wp-cli or mysqldump and files
// through rsync; over SFTP or FTP a temporary PHP bridge reads the database
// (see remote.Bridge).

// Remote kinds.
const (
	RemoteProduction = "production"
	RemoteStaging    = "staging"
)

// Env for `benbow askpass`: the keychain item ssh asks for.
const (
	EnvAskPassService = "BENBOW_ASKPASS_SERVICE"
	EnvAskPassAccount = "BENBOW_ASKPASS_ACCOUNT"
)

// remoteHostRe never starts with "-": ssh would read it as an option.
var remoteHostRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

func (c *Core) remoteKeychainService() string { return c.launchctl.Prefix + ".remote" }

func remoteAccount(site, name string) string { return site + "/" + name }

// remoteSecret is where a remote's password lives: the login keychain.
// Unlike MySQL passwords it is the user's, so any character is allowed.
func (c *Core) remoteSecret(site, name string) (keychain.Item, error) {
	it, err := keychain.Login(c.remoteKeychainService(), remoteAccount(site, name))
	it.Label = "Benbow remote " + remoteAccount(site, name)
	return it, err
}

// defaultSyncPaths are what pull and push copy when the remote says nothing:
// the uploads, never the code (which belongs in git).
func defaultSyncPaths(framework string) []string {
	switch framework {
	case FrameworkWordPress:
		return []string{"wp-content/uploads"}
	case FrameworkLaravel:
		return []string{"storage/app/public"}
	}
	return []string{"."}
}

// SetRemote adds or changes a remote of a site. A non-nil password is
// stored in the login keychain ("" deletes it).
func (c *Core) SetRemote(ctx context.Context, r store.Remote, password *string) (store.Remote, error) {
	site, err := c.Store.Site(ctx, r.Site)
	if err != nil {
		return r, err
	}
	if r.Name == "" {
		r.Name = r.Kind
	}
	switch {
	case r.Kind != RemoteProduction && r.Kind != RemoteStaging:
		return r, errcode.Errorf(errcode.InvalidInput, "kind must be production or staging")
	case !slices.Contains([]string{remote.SSH, remote.SFTP, remote.FTP, remote.FTPS}, r.Transport):
		return r, errcode.Errorf(errcode.InvalidInput, "transport must be ssh, sftp, ftp or ftps")
	case !remoteHostRe.MatchString(r.Host):
		return r, errcode.Newf(errcode.InvalidInput, "bad host %q", r.Host)
	case r.User == "" || strings.ContainsAny(r.User, "\r\n\x00"):
		return r, errcode.Errorf(errcode.InvalidInput, "a user is needed (on one line)")
	case (r.Transport == remote.SSH || r.Transport == remote.SFTP) && (strings.ContainsAny(r.User, " @:/") || strings.HasPrefix(r.User, "-")):
		// ssh gets user@host: "@" would change the host, a leading "-" would
		// be an option. FTP logins only travel in USER, so Aruba's
		// "123456@aruba.it" is fine there.
		return r, errcode.Errorf(errcode.InvalidInput, "an SSH user has no spaces, @, : or / and does not start with -")
	case r.Path == "" || strings.ContainsAny(r.Path, "\n\x00"):
		return r, errcode.Errorf(errcode.InvalidInput, "the remote project folder is needed")
	case !strings.HasPrefix(r.URL, "https://") && !strings.HasPrefix(r.URL, "http://"):
		return r, errcode.Errorf(errcode.InvalidInput, "the remote site's address must start with https:// or http://")
	case r.Port < 0 || r.Port > 65535:
		return r, errcode.Errorf(errcode.InvalidInput, "bad port")
	}
	r.URL = strings.TrimRight(r.URL, "/")
	if r.Webroot == "" && site.Framework == FrameworkLaravel {
		r.Webroot = "public"
	}
	if len(r.Paths) == 0 {
		r.Paths = defaultSyncPaths(site.Framework)
	}
	for _, p := range append(slices.Clone(r.Paths), r.Webroot) {
		if strings.HasPrefix(p, "/") || slices.Contains(strings.Split(p, "/"), "..") {
			return r, errcode.Newf(errcode.InvalidInput, "%q must be relative to the project folder", p)
		}
	}
	if r.Excludes == nil {
		r.Excludes = []string{".git", "node_modules", ".DS_Store", "cache"}
	}
	if password != nil {
		kc, err := c.remoteSecret(r.Site, r.Name)
		if err != nil {
			return r, err
		}
		if *password == "" {
			_, err = kc.Delete(ctx)
		} else {
			err = kc.Set(ctx, *password)
		}
		if err != nil {
			return r, err
		}
	}
	return r, c.Store.PutRemote(ctx, r)
}

// ListRemotes returns a site's remotes.
func (c *Core) ListRemotes(ctx context.Context, site string) ([]store.Remote, error) {
	if _, err := c.Store.Site(ctx, site); err != nil {
		return nil, err
	}
	return c.Store.ListRemotes(ctx, site)
}

// RemoveRemote forgets a remote and its password.
func (c *Core) RemoveRemote(ctx context.Context, site, name string) error {
	if _, err := c.Store.Remote(ctx, site, name); err != nil {
		return err
	}
	if kc, err := c.remoteSecret(site, name); err == nil {
		_, _ = kc.Delete(ctx)
	}
	return c.Store.DeleteRemote(ctx, site, name)
}

// AskPass prints the password of the keychain item named by the
// environment (ssh runs `benbow askpass` through SSH_ASKPASS).
func (c *Core) AskPass(ctx context.Context) (string, error) {
	service, account := os.Getenv(EnvAskPassService), os.Getenv(EnvAskPassAccount)
	if service != c.remoteKeychainService() || account == "" {
		return "", errcode.Errorf(errcode.InvalidInput, "askpass only answers for Benbow's remotes")
	}
	kc, err := keychain.Login(service, account)
	if err != nil {
		return "", err
	}
	return kc.Get(ctx)
}

// server returns how to log in to a remote, with its stored password.
func (c *Core) server(ctx context.Context, r store.Remote) (remote.Server, error) {
	s := remote.Server{Transport: r.Transport, Host: r.Host, Port: r.Port, User: r.User}
	kc, err := c.remoteSecret(r.Site, r.Name)
	if err != nil {
		return s, err
	}
	if pw, err := kc.Get(ctx); err == nil {
		s.Password = pw
	} else if !errors.Is(err, keychain.ErrNotFound) {
		return s, err
	}
	if s.Password != "" && (r.Transport == remote.SSH || r.Transport == remote.SFTP) {
		exe, err := os.Executable()
		if err != nil {
			return s, fmt.Errorf("locate benbow: %w", err)
		}
		s.AskPass = exe
		s.AskPassEnv = []string{EnvAskPassService + "=" + kc.Service, EnvAskPassAccount + "=" + kc.Account}
	}
	if (r.Transport == remote.FTP || r.Transport == remote.FTPS) && s.Password == "" {
		return s, errcode.Errorf(errcode.InvalidInput, "FTP needs the password: set it with benbow remote set … --password")
	}
	return s, nil
}

// SyncOptions choose what a pull or push moves.
type SyncOptions struct {
	DryRun bool
	// NoFiles and NoDatabase leave one of them out.
	NoFiles, NoDatabase bool
	// IgnorePHP pushes even to a server whose PHP is older than the site's.
	IgnorePHP bool
}

// SyncResult reports a pull or push.
type SyncResult struct {
	Site   string `json:"site"`
	Remote string `json:"remote"`
	DryRun bool   `json:"dry_run"`
	// Files changed (or that would change), relative to the project.
	Files []string `json:"files"`
	// Database is the local database replaced (pull) or the remote one
	// (push), when the database was synced.
	Database string `json:"database,omitempty"`
	URLFrom  string `json:"url_from,omitempty"`
	URLTo    string `json:"url_to,omitempty"`
	// Snapshot is taken before a pull (to undo it) or a push.
	Snapshot string `json:"snapshot,omitempty"`
	// Backup is the folder where a push saved the remote database and the
	// files it replaced.
	Backup string `json:"backup,omitempty"`
	// Steps say what happened (or would), in words.
	Steps []string `json:"steps"`
}

// Pull copies a remote's database and files into the site. A snapshot is
// taken first; WordPress addresses are replaced with the local one.
func (c *Core) Pull(ctx context.Context, name, remoteName string, opts SyncOptions) (SyncResult, error) {
	var res SyncResult
	err := c.locked(ctx, func() error {
		var err error
		res, err = c.pull(ctx, name, remoteName, opts)
		return err
	})
	return res, err
}

func (c *Core) pull(ctx context.Context, name, remoteName string, opts SyncOptions) (SyncResult, error) {
	site, err := c.Store.Site(ctx, name)
	if err != nil {
		return SyncResult{}, err
	}
	r, err := c.Store.Remote(ctx, name, remoteName)
	if err != nil {
		return SyncResult{}, err
	}
	srv, err := c.server(ctx, r)
	if err != nil {
		return SyncResult{}, err
	}
	res := SyncResult{Site: name, Remote: r.Name, DryRun: opts.DryRun, Files: []string{}, Steps: []string{}}
	localURL := siteURL(site, c.publicHTTPS(ctx))
	if !opts.DryRun {
		snap, err := c.createSnapshot(ctx, name, SnapshotPrePull, "before pulling from "+r.Name, "")
		if err != nil {
			return res, err
		}
		res.Snapshot = snap.ID
		res.Steps = append(res.Steps, "snapshot "+snap.ID+" taken (restore it to undo the pull)")
	}
	if !opts.NoFiles {
		changed, err := c.pullFiles(ctx, srv, r, projectRoot(site), opts.DryRun)
		if err != nil {
			return res, err
		}
		res.Files = changed
		res.Steps = append(res.Steps, fmt.Sprintf("%d files from %s", len(changed), strings.Join(r.Paths, ", ")))
	}
	if !opts.NoDatabase && (site.Framework == FrameworkWordPress || site.Framework == FrameworkLaravel) {
		if engineOf(site) == EnginePostgres {
			return res, errcode.Errorf(errcode.Unsupported, "pulling PostgreSQL databases is not supported yet")
		}
		if site.Database == "" && !opts.DryRun {
			if _, err := c.createMySQLSiteDatabase(ctx, mysqlMain, name, ""); err != nil {
				return res, err
			}
			if site, err = c.Store.Site(ctx, name); err != nil {
				return res, err
			}
		}
		res.Database = site.Database
		if opts.DryRun {
			res.Steps = append(res.Steps, "replace the local database with the remote one")
		} else {
			if err := c.pullDatabase(ctx, srv, r, site); err != nil {
				return res, err
			}
			res.Steps = append(res.Steps, "database "+site.Database+" replaced with the remote one")
		}
		if site.Framework == FrameworkWordPress && r.URL != localURL {
			res.URLFrom, res.URLTo = r.URL, localURL
			if !opts.DryRun {
				if home, err := c.wpHomeOf(ctx, mysqlFor(engineOf(site)), site.Database, c.tablePrefix(site)); err == nil && home != "" {
					res.URLFrom = home
				}
				if err := c.replaceURL(ctx, site, res.URLFrom, localURL); err != nil {
					return res, err
				}
			}
			res.Steps = append(res.Steps, "address "+res.URLFrom+" → "+localURL)
		}
	}
	return res, nil
}

// tablePrefix reads WordPress's table prefix from the site's wp-config.php.
func (c *Core) tablePrefix(site store.Site) string {
	for _, dir := range []string{site.Path, filepath.Dir(site.Path)} {
		if b, err := os.ReadFile(filepath.Join(dir, "wp-config.php")); err == nil {
			return wpconfig.Read(string(b)).TablePrefix
		}
	}
	return "wp_"
}

func (c *Core) pullFiles(ctx context.Context, srv remote.Server, r store.Remote, root string, dryRun bool) ([]string, error) {
	var all []string
	skip := remote.Skipper(r.Excludes)
	for _, p := range r.Paths {
		local := filepath.Join(root, filepath.FromSlash(p))
		remoteDir := path.Join(r.Path, p)
		if !dryRun {
			if err := os.MkdirAll(local, 0o755); err != nil {
				return all, fmt.Errorf("create %s: %w", local, err)
			}
		}
		if srv.Transport == remote.SSH {
			changed, err := srv.Rsync(ctx, srv.User+"@"+srv.Host+":"+remoteDir+"/", local+"/", r.Excludes, dryRun)
			if err != nil {
				return all, err
			}
			for _, f := range changed {
				all = append(all, path.Join(p, f))
			}
			continue
		}
		fs, err := srv.Open(ctx)
		if err != nil {
			return all, err
		}
		changed, err := mirrorDown(ctx, fs, remoteDir, local, skip, dryRun)
		_ = fs.Close()
		for _, f := range changed {
			all = append(all, path.Join(p, f))
		}
		if err != nil {
			return all, err
		}
	}
	slices.Sort(all)
	return all, nil
}

// mirrorDown downloads the files of remoteDir that local lacks or has
// older, keeping the remote times.
func mirrorDown(ctx context.Context, fs remote.FS, remoteDir, local string, skip func(string) bool, dryRun bool) ([]string, error) {
	rem, err := fs.Walk(ctx, remoteDir, skip)
	if err != nil {
		return nil, err
	}
	loc, err := remote.LocalFiles(local, skip)
	if err != nil {
		return nil, err
	}
	changed := remote.Changed(rem, loc)
	slices.Sort(changed)
	if dryRun {
		return changed, nil
	}
	for _, rel := range changed {
		dst := filepath.Join(local, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return changed, fmt.Errorf("create %s: %w", filepath.Dir(dst), err)
		}
		tmp := dst + ".benbow-part"
		f, err := os.Create(tmp)
		if err != nil {
			return changed, fmt.Errorf("create %s: %w", tmp, err)
		}
		err = fs.Get(ctx, path.Join(remoteDir, rel), f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(tmp, dst)
		}
		if err != nil {
			_ = os.Remove(tmp)
			return changed, fmt.Errorf("download %s: %w", rel, err)
		}
		_ = os.Chtimes(dst, rem[rel].ModTime, rem[rel].ModTime)
	}
	return changed, nil
}

// remoteDB reads the database settings of the remote project over SSH.
func remoteDBSettings(ctx context.Context, srv remote.Server, r store.Remote) (mysql.Server, string, error) {
	var out bytes.Buffer
	for _, f := range []string{"wp-config.php", "../wp-config.php", ".env"} {
		out.Reset()
		cmd := "cat " + remote.Quote(path.Join(r.Path, f)) + " 2>/dev/null"
		if err := srv.Run(ctx, cmd, nil, &out); err != nil || out.Len() == 0 {
			continue
		}
		var s mysql.Server
		var db string
		if strings.HasSuffix(f, ".env") {
			env := out.String()
			s.Host, _ = dotenv.Get(env, "DB_HOST")
			port, _ := dotenv.Get(env, "DB_PORT")
			if port != "" {
				s.Host += ":" + port
			}
			s.User, _ = dotenv.Get(env, "DB_USERNAME")
			s.Password, _ = dotenv.Get(env, "DB_PASSWORD")
			db, _ = dotenv.Get(env, "DB_DATABASE")
		} else {
			cfg := wpconfig.Read(out.String())
			s.Host, s.User, s.Password, db = cfg.Values["DB_HOST"], cfg.Values["DB_USER"], cfg.Values["DB_PASSWORD"], cfg.Values["DB_NAME"]
		}
		return s, db, nil
	}
	return mysql.Server{}, "", errcode.Errorf(errcode.NotFound, "no wp-config.php or .env in "+r.Path+" on "+r.Host)
}

// remoteClientOptions is a [client] option file for mysql/mysqldump on the
// server, sent on their stdin.
func remoteClientOptions(s mysql.Server) string {
	host, port := s.Host, ""
	if h, p, ok := strings.Cut(s.Host, ":"); ok {
		host, port = h, p
	}
	var b strings.Builder
	q := func(v string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"` }
	fmt.Fprintf(&b, "[client]\nuser=%s\npassword=%s\n", q(s.User), q(s.Password))
	switch {
	case strings.HasPrefix(port, "/"):
		fmt.Fprintf(&b, "socket=%s\n", q(port))
		if host != "" {
			fmt.Fprintf(&b, "host=%s\n", q(host))
		}
	case port != "":
		fmt.Fprintf(&b, "host=%s\nport=%s\n", q(host), port)
	case host != "":
		fmt.Fprintf(&b, "host=%s\n", q(host))
	}
	return b.String()
}

// pullDatabase replaces the site's database with the remote one.
func (c *Core) pullDatabase(ctx context.Context, srv remote.Server, r store.Remote, site store.Site) error {
	s := mysqlFor(engineOf(site))
	client, port, rootPW, err := c.mysqlRootOf(ctx, s)
	if err != nil {
		return err
	}
	if _, err := c.rootQueryOf(ctx, s, "DROP DATABASE IF EXISTS `"+site.Database+"`; CREATE DATABASE `"+site.Database+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"); err != nil {
		return err
	}
	pr, pw := io.Pipe()
	dumpErr := make(chan error, 1)
	go func() {
		var err error
		if srv.Transport == remote.SSH {
			err = sshDump(ctx, srv, r, pw)
		} else {
			err = c.bridgeDump(ctx, srv, r, pw)
		}
		_ = pw.CloseWithError(err)
		dumpErr <- err
	}()
	cr, cw := io.Pipe()
	go func() {
		err := mysql.Clean(pr, cw)
		_ = cw.CloseWithError(err)
		_ = pr.CloseWithError(err)
	}()
	restoreErr := mysql.Restore(ctx, client, port, rootPW, site.Database, cr)
	_ = cr.CloseWithError(errors.New("import ended"))
	// A dump that stopped half way must not count as a pull: the snapshot
	// taken before restores the site.
	if err := <-dumpErr; err != nil {
		return fmt.Errorf("%w (restore snapshot to undo)", err)
	}
	return restoreErr
}

// sshDump writes the remote database's SQL to w: with the server's wp-cli
// for WordPress when it has one, else mysqldump with the project's
// credentials (sent on stdin, never on the command line).
func sshDump(ctx context.Context, srv remote.Server, r store.Remote, w io.Writer) error {
	if sshHasWP(ctx, srv, r) {
		return srv.Run(ctx, "cd "+remote.Quote(r.Path)+" && wp db export - --single-transaction --quiet", nil, w)
	}
	creds, db, err := remoteDBSettings(ctx, srv, r)
	if err != nil {
		return err
	}
	cmd := "mysqldump --defaults-extra-file=/dev/stdin --single-transaction --quick --routines --triggers --hex-blob --no-tablespaces " + remote.Quote(db)
	return srv.Run(ctx, cmd, strings.NewReader(remoteClientOptions(creds)), w)
}

// withBridge uploads a bridge next to the remote site, runs fn with it and
// always removes it.
func (c *Core) withBridge(ctx context.Context, srv remote.Server, r store.Remote, fn func(remote.Bridge) error) error {
	b, src, err := remote.NewBridge(r.URL)
	if err != nil {
		return err
	}
	fs, err := srv.Open(ctx)
	if err != nil {
		return err
	}
	defer fs.Close()
	where := path.Join(r.Path, r.Webroot, b.File)
	if err := fs.Put(ctx, where, strings.NewReader(src)); err != nil {
		return err
	}
	defer func() {
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		b.Bye(bg)
		_ = fs.Remove(bg, where)
	}()
	return fn(b)
}

func (c *Core) bridgeDump(ctx context.Context, srv remote.Server, r store.Remote, w io.Writer) error {
	return c.withBridge(ctx, srv, r, func(b remote.Bridge) error {
		gr, gw := io.Pipe()
		errc := make(chan error, 1)
		go func() {
			err := b.Dump(ctx, gw)
			_ = gw.CloseWithError(err)
			errc <- err
		}()
		zr, err := gzip.NewReader(gr)
		if err != nil {
			_ = gr.CloseWithError(err)
			if derr := <-errc; derr != nil {
				return derr
			}
			return errcode.New(errcode.Service, fmt.Errorf("read the database from the bridge: %w", err))
		}
		if _, err := io.Copy(w, zr); err != nil {
			return errcode.New(errcode.Service, fmt.Errorf("read the database from the bridge: %w", err))
		}
		return <-errc
	})
}

// Push copies the site's files and database to a staging remote, never to
// production. A snapshot of the site is taken first.
func (c *Core) Push(ctx context.Context, name, remoteName string, opts SyncOptions) (SyncResult, error) {
	var res SyncResult
	err := c.locked(ctx, func() error {
		var err error
		res, err = c.push(ctx, name, remoteName, opts)
		return err
	})
	return res, err
}

func (c *Core) push(ctx context.Context, name, remoteName string, opts SyncOptions) (SyncResult, error) {
	site, err := c.Store.Site(ctx, name)
	if err != nil {
		return SyncResult{}, err
	}
	r, err := c.Store.Remote(ctx, name, remoteName)
	if err != nil {
		return SyncResult{}, err
	}
	if r.Kind != RemoteStaging {
		return SyncResult{}, errcode.Newf(errcode.Unsupported, "%s is %s: Benbow only pushes to staging", r.Name, r.Kind)
	}
	srv, err := c.server(ctx, r)
	if err != nil {
		return SyncResult{}, err
	}
	pushDB := !opts.NoDatabase && site.Database != "" && (site.Framework == FrameworkWordPress || site.Framework == FrameworkLaravel)
	if pushDB && engineOf(site) == EnginePostgres {
		return SyncResult{}, errcode.Errorf(errcode.Unsupported, "pushing PostgreSQL databases is not supported yet")
	}
	res := SyncResult{Site: name, Remote: r.Name, DryRun: opts.DryRun, Files: []string{}, Steps: []string{}}
	localURL := siteURL(site, c.publicHTTPS(ctx))
	var facts remoteFacts
	backup, dbBackup := "", ""
	if opts.DryRun {
		res.Steps = append(res.Steps, "first: check the server's PHP version and save its database and the files about to be replaced")
	} else {
		snap, err := c.createSnapshot(ctx, name, SnapshotManual, "before pushing to "+r.Name, "")
		if err != nil {
			return res, err
		}
		res.Snapshot = snap.ID
		// Learn about the server and save its database before changing
		// anything on it.
		backup = c.pushBackupDir(name, r.Name)
		if pushDB {
			dbBackup = filepath.Join(backup, "database.sql.gz")
		}
		facts, err = c.prepareRemote(ctx, srv, r, dbBackup)
		switch {
		case err != nil && pushDB:
			return res, err
		case err != nil:
			res.Steps = append(res.Steps, "could not read the server's PHP version: "+err.Error())
		case dbBackup != "":
			res.Backup = backup
			res.Steps = append(res.Steps, "remote database saved to "+dbBackup)
		}
		if facts.PHP != "" && phpOlder(facts.PHP, site.PHPMinor) {
			msg := fmt.Sprintf("the server runs PHP %s, older than the site's %s", facts.PHP, site.PHPMinor)
			if facts.WebPHP && !opts.IgnorePHP {
				return res, errcode.Errorf(errcode.Conflict, msg+": change the server's PHP version (or the site's, benbow site php), or push anyway with --ignore-php; nothing was changed on the server")
			}
			if facts.WebPHP {
				res.Steps = append(res.Steps, msg+" (pushed anyway: --ignore-php)")
			} else {
				res.Steps = append(res.Steps, msg+" (command line PHP: the web one may differ)")
			}
		}
	}
	if !opts.NoFiles {
		changed, saved, err := c.pushFiles(ctx, srv, r, projectRoot(site), opts.DryRun, filepath.Join(backup, "files"))
		if saved > 0 {
			res.Backup = backup
			res.Steps = append(res.Steps, fmt.Sprintf("%d remote files saved to %s before being replaced", saved, filepath.Join(backup, "files")))
		}
		if err != nil {
			return res, err
		}
		res.Files = changed
		res.Steps = append(res.Steps, fmt.Sprintf("%d files to %s", len(changed), strings.Join(r.Paths, ", ")))
	}
	if pushDB {
		res.Database = "the remote site's"
		res.URLFrom, res.URLTo = localURL, r.URL
		res.Steps = append(res.Steps, "replace the remote database with the local one (addresses "+localURL+" → "+r.URL+")")
		if !opts.DryRun {
			if err := c.pushDatabase(ctx, srv, r, site, localURL, facts.Known); err != nil {
				// Put the remote database back as it was.
				if rerr := c.restoreRemoteDB(ctx, srv, r, dbBackup, facts.Known); rerr != nil {
					return res, fmt.Errorf("%w; putting the remote database back also failed (%w): its copy is %s", err, rerr, dbBackup)
				}
				return res, fmt.Errorf("%w; the remote database was put back as it was (copy in %s)", err, dbBackup)
			}
		}
	}
	return res, nil
}

// pushFiles uploads the changed files of the synced folders. Unless
// dryRun, the remote files about to be replaced are first copied into
// backup (saved counts them).
func (c *Core) pushFiles(ctx context.Context, srv remote.Server, r store.Remote, root string, dryRun bool, backup string) (all []string, saved int, err error) {
	skip := remote.Skipper(r.Excludes)
	for _, p := range r.Paths {
		local := filepath.Join(root, filepath.FromSlash(p))
		remoteDir := path.Join(r.Path, p)
		if srv.Transport == remote.SSH {
			changed, err := srv.Rsync(ctx, local+"/", srv.User+"@"+srv.Host+":"+remoteDir+"/", r.Excludes, true)
			if err != nil {
				return all, saved, err
			}
			if !dryRun {
				dst := filepath.Join(backup, filepath.FromSlash(p))
				if err := sshBackupFiles(ctx, srv, remoteDir, changed, dst); err != nil {
					return all, saved, err
				}
				saved += countFiles(dst)
				if changed, err = srv.Rsync(ctx, local+"/", srv.User+"@"+srv.Host+":"+remoteDir+"/", r.Excludes, false); err != nil {
					return all, saved, err
				}
			}
			for _, f := range changed {
				all = append(all, path.Join(p, f))
			}
			continue
		}
		fs, err := srv.Open(ctx)
		if err != nil {
			return all, saved, err
		}
		loc, err := remote.LocalFiles(local, skip)
		if err != nil {
			_ = fs.Close()
			return all, saved, err
		}
		rem, err := fs.Walk(ctx, remoteDir, skip)
		if err != nil {
			rem = remote.Files{}
		}
		changed := remote.Changed(loc, rem)
		slices.Sort(changed)
		for _, rel := range changed {
			all = append(all, path.Join(p, rel))
			if dryRun {
				continue
			}
			if old, ok := rem[rel]; ok && !old.Dir {
				if err := saveRemoteFile(ctx, fs, path.Join(remoteDir, rel), filepath.Join(backup, filepath.FromSlash(p), filepath.FromSlash(rel))); err != nil {
					_ = fs.Close()
					return all, saved, err
				}
				saved++
			}
			if err := fs.MkdirAll(ctx, path.Dir(path.Join(remoteDir, rel))); err != nil {
				_ = fs.Close()
				return all, saved, err
			}
			f, err := os.Open(filepath.Join(local, filepath.FromSlash(rel)))
			if err != nil {
				_ = fs.Close()
				return all, saved, fmt.Errorf("open %s: %w", rel, err)
			}
			err = fs.Put(ctx, path.Join(remoteDir, rel), f)
			_ = f.Close()
			if err != nil {
				_ = fs.Close()
				return all, saved, err
			}
		}
		_ = fs.Close()
	}
	slices.Sort(all)
	return all, saved, nil
}

// saveRemoteFile downloads a remote file into a push backup.
func saveRemoteFile(ctx context.Context, fs remote.FS, p, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(dst), err)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	err = fs.Get(ctx, p, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("save %s before replacing it: %w", p, err)
	}
	return nil
}

// countFiles counts the regular files under dir.
func countFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			n++
		}
		return nil
	})
	return n
}

// pushDatabase sends the local database to the remote, with the local
// address replaced by the remote one (WordPress: wp search-replace
// --export, which leaves the local database unchanged).
func (c *Core) pushDatabase(ctx context.Context, srv remote.Server, r store.Remote, site store.Site, localURL string, known []string) error {
	sqlFile := filepath.Join(c.Layout.Tmp, "push-"+site.Name+"-"+time.Now().Format("150405")+".sql")
	defer os.Remove(sqlFile)
	if site.Framework == FrameworkWordPress {
		res, err := c.RunToolCaptured(ctx, site.Name, ToolWP, []string{"search-replace", localURL, r.URL,
			"--all-tables-with-prefix", "--skip-columns=guid", "--precise", "--export=" + sqlFile})
		if err != nil {
			return err
		}
		if res.ExitCode != 0 {
			return errcode.Errorf(errcode.Service, "wp search-replace --export failed: "+lastChars(res.Output+res.Errors, 1000))
		}
	} else {
		s := mysqlFor(engineOf(site))
		client, port, pw, err := c.mysqlRootOf(ctx, s)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(sqlFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("create %s: %w", sqlFile, err)
		}
		err = mysql.Dump(ctx, filepath.Join(filepath.Dir(client), "mysqldump"), mysql.Server{Host: "127.0.0.1", Port: port, User: mysql.User, Password: pw, Client57: s.legacy}, site.Database, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	raw, err := os.Open(sqlFile)
	if err != nil {
		return fmt.Errorf("open %s: %w", sqlFile, err)
	}
	defer raw.Close()
	return c.sendRemoteDB(ctx, srv, r, raw, known)
}
