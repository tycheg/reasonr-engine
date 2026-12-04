// Package files keeps the content of uploaded files (compiler plan 0028):
// in memory, or in a directory with one file and its metadata per upload.
package files

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/kind"
	"github.com/tycheg/reasonr-engine/port"
)

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func read(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, kind.ErrFileTooLarge
	}
	return data, nil
}

// Memory keeps files in memory: tests and one process.
type Memory struct {
	mu    sync.Mutex
	files map[port.Tenant]map[string]memFile
}

type memFile struct {
	f    reasonr.File
	data []byte
}

// NewMemory returns an empty store.
func NewMemory() *Memory { return &Memory{files: map[port.Tenant]map[string]memFile{}} }

var _ kind.FileStore = (*Memory)(nil)

func (m *Memory) Put(_ context.Context, tenant port.Tenant, name, media string, r io.Reader, max int64) (reasonr.File, error) {
	data, err := read(r, max)
	if err != nil {
		return reasonr.File{}, err
	}
	f := reasonr.File{ID: newID(), Media: media, Size: int64(len(data)), Name: name}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.files[tenant] == nil {
		m.files[tenant] = map[string]memFile{}
	}
	m.files[tenant][f.ID] = memFile{f: f, data: data}
	return f, nil
}

func (m *Memory) Open(_ context.Context, tenant port.Tenant, id string) (io.ReadCloser, reasonr.File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mf, ok := m.files[tenant][id]
	if !ok {
		return nil, reasonr.File{}, kind.ErrNoFile
	}
	return io.NopCloser(bytes.NewReader(mf.data)), mf.f, nil
}

func (m *Memory) Stat(_ context.Context, tenant port.Tenant, id string) (reasonr.File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mf, ok := m.files[tenant][id]
	if !ok {
		return reasonr.File{}, kind.ErrNoFile
	}
	return mf.f, nil
}

// Dir keeps files in a directory: <dir>/<tenant>/<id> and <id>.json.
type Dir struct{ Root string }

var _ kind.FileStore = (*Dir)(nil)

func (d *Dir) path(tenant port.Tenant, id string) (string, error) {
	if !validID(id) {
		return "", kind.ErrNoFile
	}
	t := string(tenant)
	if t == "" || t != filepath.Base(t) || t == "." || t == ".." {
		return "", fmt.Errorf("files: invalid tenant %q", t)
	}
	return filepath.Join(d.Root, t, id), nil
}

func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (d *Dir) Put(_ context.Context, tenant port.Tenant, name, media string, r io.Reader, max int64) (reasonr.File, error) {
	data, err := read(r, max)
	if err != nil {
		return reasonr.File{}, err
	}
	f := reasonr.File{ID: newID(), Media: media, Size: int64(len(data)), Name: name}
	p, err := d.path(tenant, f.ID)
	if err != nil {
		return reasonr.File{}, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return reasonr.File{}, err
	}
	meta, _ := json.Marshal(f)
	if err := os.WriteFile(p, data, 0o640); err != nil {
		return reasonr.File{}, err
	}
	return f, os.WriteFile(p+".json", meta, 0o640)
}

func (d *Dir) Stat(_ context.Context, tenant port.Tenant, id string) (reasonr.File, error) {
	p, err := d.path(tenant, id)
	if err != nil {
		return reasonr.File{}, err
	}
	meta, err := os.ReadFile(p + ".json")
	if errors.Is(err, os.ErrNotExist) {
		return reasonr.File{}, kind.ErrNoFile
	}
	if err != nil {
		return reasonr.File{}, err
	}
	var f reasonr.File
	return f, json.Unmarshal(meta, &f)
}

func (d *Dir) Open(ctx context.Context, tenant port.Tenant, id string) (io.ReadCloser, reasonr.File, error) {
	f, err := d.Stat(ctx, tenant, id)
	if err != nil {
		return nil, f, err
	}
	p, _ := d.path(tenant, id)
	r, err := os.Open(p)
	return r, f, err
}

// Test is a store of a test mode engine: a test's file (its id starts with
// "test-", as file(name:, media:, size:) of a test makes it) has no content,
// and Stat says so; other files are the store's. Open gives a test's file a
// stand-in, so that a demo's documents show: an image with the file's name,
// or that name as text.
type Test struct {
	kind.FileStore
}

// Open returns a stand-in for a test's file.
func (t Test) Open(ctx context.Context, tenant port.Tenant, id string) (io.ReadCloser, reasonr.File, error) {
	name, ok := strings.CutPrefix(id, "test-")
	if !ok {
		return t.FileStore.Open(ctx, tenant, id)
	}
	var data []byte
	media := "text/plain; charset=utf-8"
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg":
		media = "image/svg+xml"
		var esc bytes.Buffer
		_ = xml.EscapeText(&esc, []byte(name))
		data = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320" viewBox="0 0 480 320">` +
			`<rect width="480" height="320" fill="#e8edf3"/><rect x="16" y="16" width="448" height="288" fill="none" stroke="#9aa7b6" stroke-dasharray="8 6"/>` +
			`<text x="240" y="150" text-anchor="middle" font-family="sans-serif" font-size="22" fill="#4a5868">` + esc.String() + `</text>` +
			`<text x="240" y="185" text-anchor="middle" font-family="sans-serif" font-size="14" fill="#7b8896">a test's file</text></svg>`)
	default:
		data = []byte("A test's file: " + name + "\n")
	}
	return io.NopCloser(bytes.NewReader(data)), reasonr.File{ID: id, Media: media, Size: int64(len(data)), Name: name}, nil
}

// Stat returns kind.ErrTestFile for a test's file.
func (t Test) Stat(ctx context.Context, tenant port.Tenant, id string) (reasonr.File, error) {
	if strings.HasPrefix(id, "test-") {
		return reasonr.File{}, kind.ErrTestFile
	}
	return t.FileStore.Stat(ctx, tenant, id)
}
