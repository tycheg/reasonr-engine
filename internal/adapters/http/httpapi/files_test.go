package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/internal/adapters/auth"
	"github.com/tycheg/reasonr-engine/internal/adapters/files"
	"github.com/tycheg/reasonr-engine/internal/adapters/http/httpapi"
	"github.com/tycheg/reasonr-engine/internal/adapters/memory"
	"github.com/tycheg/reasonr-engine/internal/kernel"
	"github.com/tycheg/reasonr-engine/internal/ports"
	"github.com/tycheg/reasonr-engine/internal/testmodels"
	"github.com/tycheg/reasonr-engine/port"
)

// TestFiles: an upload gives a token a command takes; the kernel replaces
// the token's metadata with the stored ones and rejects an unknown file;
// the content is served at /api/files/{id} (compiler plan 0028).
func TestFiles(t *testing.T) {
	m, err := reasonr.Build(testmodels.Dir("files"), reasonr.Options{})
	if err != nil {
		t.Fatal(err)
	}
	programs := kernel.NewPrograms()
	programs.Set(port.DefaultTenant, m)
	store := memory.NewStore(programs)
	fs := files.NewMemory()
	k, err := kernel.New(kernel.Config{Programs: programs, Store: store, Timers: store, Clock: memory.NewClock(memory.DefaultNow), Files: fs})
	if err != nil {
		t.Fatal(err)
	}
	s := httpapi.New(k, ports.EdgeDeps{Auth: auth.Chain{"Test": auth.Test{Catalog: programs}}}, httpapi.Options{AllPublic: true, Files: fs})
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	do := func(method, path, ctype, body string) (int, string) {
		t.Helper()
		r, _ := http.NewRequestWithContext(context.Background(), method, srv.URL+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Test role=admin")
		if ctype != "" {
			r.Header.Set("Content-Type", ctype)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	code, body := do("POST", "/api/files?name=license.jpg", "image/jpeg", "JPEGDATA")
	if code != http.StatusCreated {
		t.Fatalf("upload: %d %s", code, body)
	}
	var up struct{ File, ID string }
	_ = json.Unmarshal([]byte(body), &up)
	// A client claims another size: the stored metadata win.
	forged := strings.Replace(up.File, "|8|", "|1|", 1)
	d1 := "00000000-0000-0000-0000-0000000000d1"
	if code, body := do("POST", "/api/Driver/"+d1+"/Upload", "application/json", `{"doc":`+strconvQuote(forged)+`}`); code != 200 {
		t.Fatalf("Upload: %d %s", code, body)
	}
	_, view := do("GET", "/api/Driver/License?driverId="+d1, "", "")
	if !strings.Contains(view, `"size":"8"`) && !strings.Contains(view, `"size":8`) {
		t.Fatalf("License: %s", view)
	}
	if code, body := do("POST", "/api/Driver/"+d1+"/Upload", "application/json", `{"doc":"ffffffffffffffffffffffffffffffff|image/png|1|x.png"}`); !strings.Contains(body, "invalidArgument") {
		t.Fatalf("an unknown file: %d %s", code, body)
	}
	// Files in a list are checked one by one.
	if code, body := do("POST", "/api/Driver/"+d1+"/AddPhotos", "application/json", `{"more":[`+strconvQuote(forged)+`]}`); code != 200 {
		t.Fatalf("AddPhotos: %d %s", code, body)
	}
	if _, view := do("GET", "/api/Driver/License?driverId="+d1, "", ""); !strings.Contains(view, `"photos":[{"id":"`+up.ID+`","name":"license.jpg","media":"image/jpeg","size":8}]`) {
		t.Fatalf("photos: %s", view)
	}
	if code, body := do("POST", "/api/Driver/"+d1+"/AddPhotos", "application/json", `{"more":[`+strconvQuote(forged)+`,"ffffffffffffffffffffffffffffffff|image/png|1|x.png"]}`); !strings.Contains(body, "invalidArgument") {
		t.Fatalf("an unknown file in a list: %d %s", code, body)
	}
	if code, got := do("GET", "/api/files/"+up.ID, "", ""); code != 200 || got != "JPEGDATA" {
		t.Fatalf("download: %d %q", code, got)
	}
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
