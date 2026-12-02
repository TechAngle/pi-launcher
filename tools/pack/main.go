// Command pack puts files into a .zip or .tar.gz archive (picked by the
// output name) so `task release` works the same on Windows and Linux without
// zip/tar installed. Files are stored flat, by base name; executables get
// mode 0755. With -sums it writes a sha256sum-style checksum file instead.
//
//	go run ./tools/pack out.zip file1 file2...
//	go run ./tools/pack -sums SHA256SUMS.txt file1 file2...
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: pack <out.zip|out.tar.gz> <file>...")
		os.Exit(2)
	}
	var err error
	if os.Args[1] == "-sums" && len(os.Args) > 3 {
		err = sums(os.Args[2], os.Args[3:])
	} else {
		err = pack(os.Args[1], os.Args[2:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pack:", err)
		os.Exit(1)
	}
}

func pack(out string, files []string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	switch {
	case strings.HasSuffix(out, ".zip"):
		err = writeZip(f, files)
	case strings.HasSuffix(out, ".tar.gz"), strings.HasSuffix(out, ".tgz"):
		err = writeTarGz(f, files)
	default:
		err = fmt.Errorf("unknown archive type %q", out)
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func mode(name string) int64 {
	base := filepath.Base(name)
	if strings.HasSuffix(base, ".exe") || !strings.Contains(base, ".") {
		return 0o755
	}
	return 0o644
}

func writeZip(w io.Writer, files []string) error {
	zw := zip.NewWriter(w)
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		h := &zip.FileHeader{Name: filepath.Base(name), Method: zip.Deflate, Modified: time.Now()}
		h.SetMode(os.FileMode(mode(name)))
		fw, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeTarGz(w io.Writer, files []string) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		h := &tar.Header{Name: filepath.Base(name), Mode: mode(name), Size: int64(len(data)), ModTime: time.Now(), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// sums writes "<sha256>  <base name>" lines, the format `sha256sum -c` reads.
func sums(out string, files []string) error {
	var b strings.Builder
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(h.Sum(nil)), filepath.Base(name))
	}
	return os.WriteFile(out, []byte(b.String()), 0o644)
}
