/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tarGz is a gzip'd tar of headers, each regular file holding its Linkname's
// bytes as content.
func tarGz(f *testing.F, headers ...tar.Header) []byte {
	f.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, h := range headers {
		body := ""
		if h.Typeflag == tar.TypeReg {
			body, h.Linkname = h.Linkname, ""
			h.Size = int64(len(body))
		}
		if err := tw.WriteHeader(&h); err != nil {
			f.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			f.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		f.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		f.Fatal(err)
	}
	return buf.Bytes()
}

// FuzzReadTree feeds readTree the gzip'd tar a run sends or brings back over
// the network (Scorecard Fuzzing, alert 33): it never panics, never writes
// past the cap, and nothing it writes lands outside its root, whatever names
// and links the tar holds.
func FuzzReadTree(f *testing.F) {
	f.Add(tarGz(f, tar.Header{Name: "a.txt", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: "first\n"},
		tar.Header{Name: "sub/", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "sub/b.txt", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: "b\n"}))
	f.Add(tarGz(f, tar.Header{Name: "../escape", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: "x"}))
	f.Add(tarGz(f, tar.Header{Name: "up", Typeflag: tar.TypeSymlink, Linkname: ".."},
		tar.Header{Name: "up/escape", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: "x"}))
	f.Add(tarGz(f, tar.Header{Name: "abs", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
		tar.Header{Name: "abs/passwd", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: "x"}))
	f.Add(tarGz(f, tar.Header{Name: "big", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: strings.Repeat("x", 100)}))
	f.Add([]byte("not gzip"))
	const max = 64
	f.Fuzz(func(t *testing.T, data []byte) {
		outer := t.TempDir()
		dir := filepath.Join(outer, "root")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = root.Close() }()
		_, _ = readTree(bytes.NewReader(data), root, max)
		var total int64
		err = filepath.Walk(outer, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if p != outer && p != dir && !strings.HasPrefix(p, dir+string(filepath.Separator)) {
				t.Errorf("readTree wrote %s, outside its root", p)
			}
			if info.Mode().IsRegular() {
				total += info.Size()
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if total > max {
			t.Errorf("readTree wrote %d bytes of files, over the cap of %d", total, max)
		}
	})
}
