package files

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/tycheg/reasonr-engine/kind"
	"github.com/tycheg/reasonr-engine/port"
)

// TestStores: put, stat and open by tenant; another tenant, a bad id and a
// file over the limit are refused.
func TestStores(t *testing.T) {
	for name, s := range map[string]kind.FileStore{"memory": NewMemory(), "dir": &Dir{Root: t.TempDir()}} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f, err := s.Put(ctx, "t1", "a.txt", "text/plain", "Staff:s1", strings.NewReader("hello"), 10)
			if err != nil || f.Size != 5 || f.Name != "a.txt" {
				t.Fatalf("Put: %+v %v", f, err)
			}
			got, err := s.Stat(ctx, "t1", f.ID)
			if err != nil || got != f {
				t.Fatalf("Stat: %+v %v", got, err)
			}
			r, _, err := s.Open(ctx, "t1", f.ID)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(r)
			_ = r.Close()
			if string(b) != "hello" {
				t.Fatalf("Open: %q", b)
			}
			for _, c := range []struct {
				tenant port.Tenant
				id     string
			}{{"t2", f.ID}, {"t1", "../../etc/passwd"}, {"t1", "ffffffffffffffffffffffffffffffff"}} {
				if _, err := s.Stat(ctx, c.tenant, c.id); !errors.Is(err, kind.ErrNoFile) {
					t.Errorf("Stat(%s, %s): %v", c.tenant, c.id, err)
				}
			}
			if _, err := s.Put(ctx, "t1", "b.txt", "text/plain", "Staff:s1", strings.NewReader("too long text"), 5); !errors.Is(err, kind.ErrFileTooLarge) {
				t.Errorf("a large file: %v", err)
			}
			// The owner is kept; a file a command took survives the sweep,
			// another upload of the time before is gone.
			if o, err := s.Owner(ctx, "t1", f.ID); err != nil || o != "Staff:s1" {
				t.Fatalf("Owner: %q %v", o, err)
			}
			loose, _ := s.Put(ctx, "t1", "c.txt", "text/plain", "Staff:s1", strings.NewReader("x"), 10)
			if err := s.Attach(ctx, "t1", []string{f.ID}); err != nil {
				t.Fatal(err)
			}
			if n, err := s.Sweep(ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
				t.Fatalf("a sweep of older uploads: %d %v", n, err)
			}
			if n, err := s.Sweep(ctx, time.Now().Add(time.Minute)); err != nil || n != 1 {
				t.Fatalf("Sweep: %d %v", n, err)
			}
			if _, err := s.Stat(ctx, "t1", loose.ID); !errors.Is(err, kind.ErrNoFile) {
				t.Errorf("a swept upload: %v", err)
			}
			if _, err := s.Stat(ctx, "t1", f.ID); err != nil {
				t.Errorf("an attached file was swept: %v", err)
			}
		})
	}
}

// TestTestFiles: a test mode store knows a test's file by its id and says
// so; another unknown file is none.
func TestTestFiles(t *testing.T) {
	s := Test{FileStore: NewMemory()}
	if _, err := s.Stat(context.Background(), port.DefaultTenant, "test-license.jpg"); !errors.Is(err, kind.ErrTestFile) {
		t.Fatalf("a test's file: %v", err)
	}
	if _, err := s.Stat(context.Background(), port.DefaultTenant, "ffff"); !errors.Is(err, kind.ErrNoFile) {
		t.Fatalf("an unknown file: %v", err)
	}
	// A test's file opens as a stand-in: an image with its name, or text.
	r, f, err := s.Open(context.Background(), port.DefaultTenant, "test-license.jpg")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(r)
	if f.Media != "image/svg+xml" || f.Name != "license.jpg" || f.Size != int64(len(data)) || !strings.Contains(string(data), ">license.jpg<") {
		t.Fatalf("an image stand-in: %+v %s", f, data)
	}
	if _, f, err = s.Open(context.Background(), port.DefaultTenant, "test-papers.pdf"); err != nil || !strings.HasPrefix(f.Media, "text/plain") {
		t.Fatalf("a document stand-in: %+v %v", f, err)
	}
	if _, _, err := s.Open(context.Background(), port.DefaultTenant, "ffff"); !errors.Is(err, kind.ErrNoFile) {
		t.Fatalf("an unknown file opens: %v", err)
	}
}
