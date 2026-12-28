// simplex-libs downloads the prebuilt SimpleX Chat core (libsimplex and
// the Haskell libraries it needs) for the core version of this module,
// checks its sha256, and unpacks it into a folder. It can also print the
// linker flags cgo needs to link against that folder.
//
// Usage:
//
//	simplex-libs -dir libs            download and unpack (skipped if done)
//	simplex-libs -dir libs -ldflags   print the CGO_LDFLAGS value for libs
//
// The zips come from https://github.com/simplex-chat/simplex-chat-libs
// releases ("core-<version>"); hashes are pinned below. Only Linux is
// supported. Exits 1 on any error.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Minnowo/simplex-go/api"
)

const (
	downloadURL = "https://github.com/simplex-chat/simplex-chat-libs/releases/download/core-%s/%s"
	// The zips are about 50 MB; anything far bigger is not what we expect.
	maxZipBytes = 512 << 20
	// marker records which release a folder holds.
	marker = ".simplex-libs-release"
)

// assets are the SQLite builds of the core for api.CoreVersion, by
// GOOS/GOARCH, with their sha256 (from the release's asset digests).
var assets = map[string]struct{ name, sha256 string }{
	"linux/amd64": {"simplex-chat-libs-linux-x86_64.zip", "353a08212884e52af570afd9e69b02358b851a503af84357929ba0b56e62d3c7"},
	"linux/arm64": {"simplex-chat-libs-linux-aarch64.zip", "bc07f8dd81b3360dfe9251e1a9d89bd1fa1f5172400e06d35d18b0d9146cb6fd"},
}

func main() {
	dir := flag.String("dir", "libs", "folder to unpack the libraries into")
	ldflags := flag.Bool("ldflags", false, "print the CGO_LDFLAGS value for -dir and exit")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: simplex-libs [-dir DIR] [-ldflags]")
		os.Exit(1)
	}
	var err error
	if *ldflags {
		err = printLDFlags(*dir)
	} else {
		err = fetch(*dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "simplex-libs:", err)
		os.Exit(1)
	}
}

// fetch downloads and unpacks the libraries into dir, unless dir already
// holds this release. The new folder replaces dir only when complete.
func fetch(dir string) error {
	asset, ok := assets[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return fmt.Errorf("no prebuilt core for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if have, err := os.ReadFile(filepath.Join(dir, marker)); err == nil && string(have) == api.CoreVersion {
		fmt.Printf("%s already holds core %s\n", dir, api.CoreVersion)
		return nil
	}
	if err := replaceable(dir); err != nil {
		return err
	}

	parent := filepath.Dir(filepath.Clean(dir))
	zipFile, err := os.CreateTemp(parent, ".simplex-libs-*.zip")
	if err != nil {
		return err
	}
	url := fmt.Sprintf(downloadURL, api.CoreVersion, asset.name)
	fmt.Printf("downloading %s\n", url)
	err = download(url, zipFile, asset.sha256)
	err = errors.Join(err, zipFile.Close())
	if err == nil {
		err = install(zipFile.Name(), dir, parent)
	}
	return errors.Join(err, os.Remove(zipFile.Name()))
}

// install unpacks the zip into a new folder next to dir and swaps it in
// for dir (fetch checked that dir may be replaced). On failure the new
// folder is removed and dir is unchanged.
func install(zipPath, dir, parent string) error {
	tmpDir, err := os.MkdirTemp(parent, ".simplex-libs-*")
	if err != nil {
		return err
	}
	// MkdirTemp makes it private (0700); the libraries are shipped and
	// read by other users like any installed library.
	err = os.Chmod(tmpDir, 0o755)
	n := 0
	if err == nil {
		n, err = unpack(zipPath, tmpDir)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(tmpDir, marker), []byte(api.CoreVersion), 0o644)
	}
	if err == nil {
		err = os.RemoveAll(dir)
	}
	if err == nil {
		err = os.Rename(tmpDir, dir)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(tmpDir))
	}
	fmt.Printf("unpacked %d files of core %s into %s\n", n, api.CoreVersion, dir)
	return nil
}

// replaceable fails unless dir is missing, empty, or holds the marker of
// an earlier download, so a wrong -dir never deletes someone's folder.
func replaceable(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
		return nil
	}
	return fmt.Errorf("%s exists and was not made by simplex-libs; not replacing it", dir)
}

// download writes url to f and checks its sha256.
func download(url string, f *os.File, want string) (err error) {
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxZipBytes+1))
	if err != nil {
		return err
	}
	if n > maxZipBytes {
		return fmt.Errorf("%s: larger than %d bytes", url, maxZipBytes)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%s: sha256 is %s, want %s", url, got, want)
	}
	return nil
}

// unpack extracts the files under libs/ in the zip into dir, flat. Any
// other entry (nested folders, "..", links) is an error.
func unpack(zipPath, dir string) (n int, err error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	for _, f := range r.File {
		if f.Name == "libs/" {
			continue
		}
		name := strings.TrimPrefix(f.Name, "libs/")
		if name == f.Name || name == "" || strings.Contains(name, "/") || name == ".." || path.Clean(name) != name {
			return n, fmt.Errorf("unexpected zip entry %q", f.Name)
		}
		if !f.Mode().IsRegular() {
			return n, fmt.Errorf("zip entry %q is not a regular file", f.Name)
		}
		if err := extract(f, filepath.Join(dir, name)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func extract(f *zip.File, dst string) (err error) {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, maxZipBytes+1))
	if err == nil && n > maxZipBytes {
		err = fmt.Errorf("zip entry %q is larger than %d bytes", f.Name, maxZipBytes)
	}
	return errors.Join(err, out.Close())
}

// printLDFlags prints the CGO_LDFLAGS value that links against dir:
// libsimplex, the Haskell runtime library (its hs_init_with_rtsopts is
// called directly), and an rpath so programs find the folder at run time.
func printLDFlags(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	// The flags are printed unquoted for CGO_LDFLAGS; a path that would
	// need quoting is refused instead of printed wrong.
	if strings.ContainsAny(abs, " \t\n'\"\\$") {
		return fmt.Errorf("%q: the path must not contain spaces, quotes, backslashes or $", abs)
	}
	if _, err := os.Stat(filepath.Join(abs, "libsimplex.so")); err != nil {
		return fmt.Errorf("%s has no libsimplex.so: run simplex-libs -dir %s first", abs, dir)
	}
	rts, err := filepath.Glob(filepath.Join(abs, "libHSrts-*_thr-*.so"))
	if err != nil {
		return err
	}
	if len(rts) != 1 {
		return fmt.Errorf("%s: want one threaded Haskell runtime library, found %d", abs, len(rts))
	}
	fmt.Printf("-L%s -lsimplex %s -Wl,-rpath,%s\n", abs, rts[0], abs)
	return nil
}
