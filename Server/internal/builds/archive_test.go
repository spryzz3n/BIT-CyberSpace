package builds

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type entry struct {
	name, body string
	mode       fs.FileMode
}

// makeZip writes an archive of name, body pairs.
func makeZip(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			header.SetMode(e.mode)
		}
		f, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func open(t *testing.T, raw []byte) (*archive, error) {
	t.Helper()
	name := filepath.Join(t.TempDir(), "a.zip")
	if err := os.WriteFile(name, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := openArchive(name)
	if err == nil {
		t.Cleanup(func() { _ = a.Close() })
	}
	return a, err
}

// contents returns the files Docker would receive.
func contents(t *testing.T, a *archive) map[string]string {
	t.Helper()
	var b bytes.Buffer
	if err := a.writeTar(&b); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	r := tar.NewReader(&b)
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Mode&0o111 == 0 {
			t.Errorf("%s is not executable", h.Name)
		}
		body, _ := io.ReadAll(r)
		out[h.Name] = string(body)
	}
}

func TestArchiveFindsTheBuildFolder(t *testing.T) {
	docker := entry{name: "Dockerfile", body: "FROM x"}
	tests := []struct {
		name    string
		entries []entry
		want    []string
	}{
		{"files at the top", []entry{docker, {name: "app/", mode: fs.ModeDir | 0o755}, {name: "app/a.py"}}, []string{"Dockerfile", "app/", "app/a.py"}},
		{"zipped as a folder", []entry{{name: "lab/Dockerfile"}, {name: "lab/start.sh"}}, []string{"Dockerfile", "start.sh"}},
		{"made on windows", []entry{{name: `lab\Dockerfile`}, {name: `lab\app\a.py`}}, []string{"Dockerfile", "app/a.py"}},
		{"made on a mac", []entry{{name: "lab/Dockerfile"}, {name: "__MACOSX/lab/._Dockerfile"}, {name: "lab/.DS_Store"}}, []string{"Dockerfile"}},
		{"compose build folder", []entry{
			{name: "docker-compose.yml", body: "services: {web: {build: ./web}}"}, {name: "web/Dockerfile"}, {name: "notes.txt"},
		}, []string{"Dockerfile"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := open(t, makeZip(t, tt.entries...))
			if err != nil {
				t.Fatal(err)
			}
			got := contents(t, a)
			if len(got) != len(tt.want) {
				t.Fatalf("files = %q; want %q", got, tt.want)
			}
			for _, name := range tt.want {
				if _, ok := got[name]; !ok {
					t.Errorf("files = %q; want %s", got, name)
				}
			}
		})
	}
}

func TestArchiveRefusals(t *testing.T) {
	docker := entry{name: "Dockerfile", body: "FROM x"}
	compose := func(body string) entry { return entry{name: "docker-compose.yml", body: body} }
	many := make([]entry, maxFiles+1)
	for i := range many {
		many[i] = entry{name: strings.Repeat("a", i%200+1) + "/" + strings.Repeat("b", i/200+1)}
	}
	tests := map[string]struct {
		raw  []byte
		want string
	}{
		"not a zip":           {[]byte("hello"), "not a .zip"},
		"no dockerfile":       {makeZip(t, entry{name: "a.py"}, entry{name: "b.py"}), "no Dockerfile"},
		"dockerfile folder":   {makeZip(t, entry{name: "Dockerfile/", mode: fs.ModeDir | 0o755}, entry{name: "b"}), "no Dockerfile"},
		"path above":          {makeZip(t, docker, entry{name: "../../etc/cron.d/x"}), "unsafe path"},
		"path above windows":  {makeZip(t, docker, entry{name: `..\x`}), "unsafe path"},
		"absolute path":       {makeZip(t, docker, entry{name: "/etc/passwd"}), "unsafe path"},
		"link":                {makeZip(t, docker, entry{name: "x", body: "/etc/shadow", mode: fs.ModeSymlink | 0o777}), "link or special file"},
		"file twice":          {makeZip(t, docker, docker), "twice"},
		"too many files":      {makeZip(t, many...), "more than 10000 files"},
		"two compose files":   {makeZip(t, docker, compose(""), entry{name: "compose.yaml"}), "more than one compose file"},
		"build folder above":  {makeZip(t, docker, compose("services: {w: {build: ../}}")), "must be inside the archive"},
		"dockerfile above":    {makeZip(t, docker, compose("services: {w: {build: {context: ., dockerfile: ../D}}}")), "must be inside the build folder"},
		"build folder absent": {makeZip(t, docker, compose("services: {w: {build: ./web}}")), "no web/Dockerfile"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := open(t, tt.raw)
			if !errors.Is(err, ErrInvalidInput) || !strings.Contains(Message(err), tt.want) {
				t.Fatalf("error = %v; want invalid input about %q", err, tt.want)
			}
		})
	}
}

func TestArchiveRefusesOversizedAndDishonestFiles(t *testing.T) {
	a, err := open(t, makeZip(t, entry{name: "Dockerfile", body: "FROM x"}, entry{name: "big", body: "0123456789"}))
	if err != nil {
		t.Fatal(err)
	}
	big := a.files["big"]

	big.UncompressedSize64 = maxUnpackedBytes + 1
	if _, err := checkFiles(a.zip.File); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "when unpacked") {
		t.Fatalf("checkFiles() = %v; want too large", err)
	}
	// A file longer than it declares is cut off or refused, never streamed
	// past what was checked.
	big.UncompressedSize64 = 4
	var out bytes.Buffer
	_ = copyFile(&out, big)
	if out.Len() > 4 {
		t.Fatalf("copied %d bytes of a file declaring 4", out.Len())
	}
}

func TestComposeSettings(t *testing.T) {
	a, err := open(t, makeZip(t,
		entry{name: "Dockerfile", body: "FROM x"},
		entry{name: "docker-compose.yml", body: `
version: "3"
x-note: anything
services:
  web:
    build:
      context: .
      args: {PORT: 80, DEBUG: true}
    container_name: web
    ports: ["8080:80"]
    restart: always
    environment:
      - FLAG=FLAG{a "b" \c}
      - EMPTY=
networks: {lab: {}}
`}))
	if err != nil {
		t.Fatal(err)
	}
	if got := contents(t, a)["Dockerfile"]; got != "FROM x\nENV EMPTY=\"\"\nENV FLAG=\"FLAG{a \\\"b\\\" \\\\c}\"\n" {
		t.Errorf("Dockerfile = %q", got)
	}
	if a.compose.args["PORT"] != "80" || a.compose.args["DEBUG"] != "true" {
		t.Errorf("args = %v", a.compose.args)
	}
	if got := strings.Join(a.compose.ignored, " "); got != "container_name ports restart" {
		t.Errorf("ignored = %q", got)
	}
}

func TestComposeRefusals(t *testing.T) {
	for setting, want := range map[string]string{
		"privileged: true":                 "control of the server",
		"cap_add: [SYS_ADMIN]":             "control of the server",
		"volumes: ['/:/host']":             "folders outside their image",
		"network_mode: host":               "lab network",
		"devices: [/dev/sda]":              "devices",
		"pid: host":                        "processes",
		"command: ./run":                   "CMD in the Dockerfile",
		"userns_mode: host":                "not supported",
		"environment: {A: }":               `plain value for "A"`,
		"environment: [HOME]":              `value for "HOME"`,
		"environment: {A: \"${SECRET}\"}":  "without $",
		"environment: {A: \"x\\nRUN id\"}": "single line",
		"environment: {\"A B\": x}":        "A B",
	} {
		_, err := parseCompose("compose.yml", []byte("services:\n  web:\n    build: .\n    "+setting+"\n"))
		if !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v; want %q", setting, err, want)
		}
	}
	for body, want := range map[string]string{
		"services: {web: {build: .}, db: {image: mysql}}": "it has 2",
		"services: {}":                                          "it has 0",
		"services: {web: {image: nginx}}":                       "needs a build",
		"services: {web: {build: .}}\nvolumes: {data: {}}":      `"volumes" is not supported`,
		"services: {web: {build: {context: ., network: host}}}": `"network" is not supported`,
		"services: [": "not valid YAML",
		"- a":         "not valid YAML",
	} {
		_, err := parseCompose("compose.yml", []byte(body))
		if !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v; want %q", body, err, want)
		}
	}
}
