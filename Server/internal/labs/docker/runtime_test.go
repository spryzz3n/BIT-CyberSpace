package docker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/pkg/stdcopy"
	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/labs"
)

// fakeDaemon answers the few Docker Engine API calls the runtime makes, so
// the requests can be checked without a Docker daemon.
type fakeDaemon struct {
	mu       sync.Mutex
	created  map[string]any // decoded body of the last create
	name     string         // name of the last create
	started  []string
	removed  []string
	existing map[string]bool
	listing  string
	logsFail bool
	logsHang bool
	exited   bool     // the containers' program has ended
	tail     string   // asked for in the last log read
	calls    []string // log reads and removals, in order
}

// fakeLogs records what the runtime saved.
type fakeLogs struct {
	saved   map[string]string
	created time.Time
	err     error
}

func (l *fakeLogs) Save(name string, created time.Time, write func(io.Writer) error) error {
	if l.err != nil {
		return l.err
	}
	var text strings.Builder
	if err := write(&text); err != nil {
		return err
	}
	if l.saved == nil {
		l.saved = map[string]string{}
	}
	l.saved[name], l.created = text.String(), created
	return nil
}

var apiVersion = regexp.MustCompile(`^/v[0-9.]+`)

func (d *fakeDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()

	path := apiVersion.ReplaceAllString(r.URL.Path, "")
	w.Header().Set("Api-Version", "1.47")
	switch {
	case path == "/_ping":
		_, _ = w.Write([]byte("OK"))

	case r.Method == http.MethodPost && path == "/containers/create":
		d.name = r.URL.Query().Get("name")
		_ = json.NewDecoder(r.Body).Decode(&d.created)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"Id":"abc123","Warnings":[]}`))

	case r.Method == http.MethodPost && strings.HasSuffix(path, "/start"):
		d.started = append(d.started, strings.TrimSuffix(strings.TrimPrefix(path, "/containers/"), "/start"))
		w.WriteHeader(http.StatusNoContent)

	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/containers/"):
		name := strings.TrimPrefix(path, "/containers/")
		if r.URL.Query().Get("force") != "1" || r.URL.Query().Get("v") != "1" {
			http.Error(w, `{"message":"expected force and volume removal"}`, http.StatusBadRequest)
			return
		}
		if !d.existing[name] {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"No such container: ` + name + `"}`))
			return
		}
		d.removed = append(d.removed, name)
		d.calls = append(d.calls, "remove")
		w.WriteHeader(http.StatusNoContent)

	case r.Method == http.MethodGet && path == "/images/json":
		_, _ = w.Write([]byte(`[
			{"Id":"sha256:1","RepoTags":["web:v2","registry:5000/team/web:v1"]},
			{"Id":"sha256:2","RepoTags":["<none>:<none>"]},
			{"Id":"sha256:3","RepoTags":null},
			{"Id":"sha256:4","RepoTags":["juice-shop:latest"]}
		]`))

	case r.Method == http.MethodGet && strings.HasPrefix(path, "/images/"):
		switch strings.TrimSuffix(strings.TrimPrefix(path, "/images/"), "/json") {
		case "registry:5000/team/web:v1":
			_, _ = w.Write([]byte(`{"Id":"sha256:1"}`))
		case "bad//name":
			http.Error(w, `{"message":"invalid reference format"}`, http.StatusBadRequest)
		case "broken":
			http.Error(w, `{"message":"storage failure"}`, http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"No such image"}`))
		}

	case r.Method == http.MethodGet && path == "/containers/json":
		if !strings.Contains(r.URL.Query().Get("filters"), "cyberspace.managed=true") {
			http.Error(w, `{"message":"expected the platform label filter"}`, http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(d.listing))

	case r.Method == http.MethodGet && strings.HasSuffix(path, "/json"):
		name := strings.TrimSuffix(strings.TrimPrefix(path, "/containers/"), "/json")
		if !d.existing[name] {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"No such container: ` + name + `"}`))
			return
		}
		state := `{"Status":"running","Running":true}`
		if d.exited {
			state = `{"Status":"exited","Running":false,"ExitCode":3}`
		}
		_, _ = w.Write([]byte(`{"Id":"abc123","Created":"2026-12-23T10:15:00.5Z","State":` + state + `}`))

	case r.Method == http.MethodGet && path == "/containers/abc123/logs":
		d.calls = append(d.calls, "logs")
		if d.logsHang {
			d.mu.Unlock()
			<-r.Context().Done()
			d.mu.Lock()
			return
		}
		q := r.URL.Query()
		d.tail = q.Get("tail")
		if d.logsFail || q.Get("stdout") != "1" || q.Get("stderr") != "1" || q.Get("timestamps") != "1" || q.Get("follow") == "1" {
			http.Error(w, `{"message":"cannot read logs"}`, http.StatusInternalServerError)
			return
		}
		_, _ = stdcopy.NewStdWriter(w, stdcopy.Stdout).Write([]byte("listening\n"))
		_, _ = stdcopy.NewStdWriter(w, stdcopy.Stderr).Write([]byte("warning\n"))

	default:
		http.Error(w, `{"message":"unexpected request"}`, http.StatusNotImplemented)
	}
}

func newTestRuntime(t *testing.T, daemon *fakeDaemon, logs LogSaver) *Runtime {
	t.Helper()
	server := httptest.NewServer(daemon)
	t.Cleanup(server.Close)

	t.Setenv("DOCKER_HOST", "tcp://"+strings.TrimPrefix(server.URL, "http://"))
	t.Setenv("DOCKER_TLS_VERIFY", "")
	t.Setenv("DOCKER_CERT_PATH", "")
	t.Setenv("DOCKER_API_VERSION", "")

	runtime, err := New(context.Background(), logs, zap.NewNop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	return runtime
}

func TestStartCreatesContainerOnNetworkWithFixedIP(t *testing.T) {
	daemon := &fakeDaemon{}
	runtime := newTestRuntime(t, daemon, &fakeLogs{})

	id, err := runtime.Start(context.Background(), labs.Container{
		Name:       "cyberspace-lab-7",
		Image:      "scenario1",
		Network:    "macvlan",
		IP:         netip.MustParseAddr("192.168.20.182"),
		InstanceID: 7,
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if id != "abc123" || daemon.name != "cyberspace-lab-7" || len(daemon.started) != 1 || daemon.started[0] != "abc123" {
		t.Fatalf("id = %q, name = %q, started = %v", id, daemon.name, daemon.started)
	}

	var body struct {
		Image      string
		Labels     map[string]string
		HostConfig struct {
			Memory, MemorySwap, NanoCpus, PidsLimit int64
			LogConfig                               struct {
				Type   string
				Config map[string]string
			}
		}
		NetworkingConfig struct {
			EndpointsConfig map[string]struct {
				IPAMConfig struct{ IPv4Address string }
			}
		}
	}
	raw, _ := json.Marshal(daemon.created)
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode create body: %v", err)
	}
	if body.Image != "scenario1" {
		t.Fatalf("Image = %q; want scenario1", body.Image)
	}
	if body.Labels[labelManaged] != "true" || body.Labels[labelInstance] != "7" {
		t.Fatalf("Labels = %v; want the platform labels", body.Labels)
	}
	if got := body.NetworkingConfig.EndpointsConfig["macvlan"].IPAMConfig.IPv4Address; got != "192.168.20.182" {
		t.Fatalf("macvlan IPv4Address = %q; want 192.168.20.182", got)
	}
	if h := body.HostConfig; h.Memory != maxMemoryBytes || h.MemorySwap != maxMemoryBytes ||
		h.NanoCpus != maxNanoCPUs || h.PidsLimit != maxProcesses {
		t.Fatalf("HostConfig = %+v; want the lab resource limits", h)
	}
	if l := body.HostConfig.LogConfig; l.Type != "json-file" ||
		l.Config["max-size"] != maxLogFileSize || l.Config["max-file"] != maxLogFiles {
		t.Fatalf("LogConfig = %+v; want a capped json-file log", l)
	}
}

func TestRemoveIgnoresMissingContainer(t *testing.T) {
	daemon := &fakeDaemon{existing: map[string]bool{"cyberspace-lab-7": true}}
	runtime := newTestRuntime(t, daemon, &fakeLogs{})

	if err := runtime.Remove(context.Background(), "cyberspace-lab-7"); err != nil {
		t.Fatalf("Remove(existing) error = %v", err)
	}
	if err := runtime.Remove(context.Background(), "cyberspace-lab-8"); err != nil {
		t.Fatalf("Remove(missing) error = %v; want nil", err)
	}
	if len(daemon.removed) != 1 || daemon.removed[0] != "cyberspace-lab-7" {
		t.Fatalf("removed = %v", daemon.removed)
	}
}

func TestRemoveSavesLogsFirst(t *testing.T) {
	daemon := &fakeDaemon{existing: map[string]bool{"cyberspace-lab-7": true}}
	logs := &fakeLogs{}
	runtime := newTestRuntime(t, daemon, logs)

	for _, name := range []string{"cyberspace-lab-7", "cyberspace-lab-8"} { // 8 does not exist
		if err := runtime.Remove(context.Background(), name); err != nil {
			t.Fatalf("Remove(%s) error = %v", name, err)
		}
	}
	if len(logs.saved) != 1 || logs.saved["cyberspace-lab-7"] != "listening\nwarning\n" {
		t.Fatalf("saved = %q; want both streams of lab 7 only", logs.saved)
	}
	if want := time.Date(2026, 12, 23, 10, 15, 0, 5e8, time.UTC); !logs.created.Equal(want) {
		t.Fatalf("created = %v; want %v", logs.created, want)
	}
	if got := strings.Join(daemon.calls, ","); got != "logs,remove" {
		t.Fatalf("calls = %s; want the log read before the removal", got)
	}
}

func TestRemoveContinuesWhenLogsCannotBeSaved(t *testing.T) {
	for name, test := range map[string]struct {
		logsFail bool
		logsHang bool
		saveErr  error
	}{
		"daemon fails": {logsFail: true},
		"daemon hangs": {logsHang: true},
		"disk is full": {saveErr: errors.New("no space left on device")},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := &fakeDaemon{existing: map[string]bool{"cyberspace-lab-7": true}, logsFail: test.logsFail, logsHang: test.logsHang}
			runtime := newTestRuntime(t, daemon, &fakeLogs{err: test.saveErr})
			runtime.saveTimeout = 200 * time.Millisecond
			if err := runtime.Remove(context.Background(), "cyberspace-lab-7"); err != nil {
				t.Fatalf("Remove() error = %v", err)
			}
			if len(daemon.removed) != 1 {
				t.Fatalf("removed = %v; want the container removed anyway", daemon.removed)
			}
		})
	}
}

func TestManagedListsLabelledContainers(t *testing.T) {
	daemon := &fakeDaemon{listing: `[
		{"Id":"a","Names":["/cyberspace-lab-7"],"Labels":{"cyberspace.managed":"true","cyberspace.lab_instance_id":"7"}},
		{"Id":"b","Names":["/cyberspace-lab-x"],"Labels":{"cyberspace.managed":"true","cyberspace.lab_instance_id":"x"}}
	]`}
	runtime := newTestRuntime(t, daemon, &fakeLogs{})

	managed, err := runtime.Managed(context.Background())
	if err != nil {
		t.Fatalf("Managed() error = %v", err)
	}
	if len(managed) != 1 || managed["cyberspace-lab-7"] != 7 {
		t.Fatalf("Managed() = %v; want only the well-formed container", managed)
	}
}

func TestImagesListsTaggedImages(t *testing.T) {
	runtime := newTestRuntime(t, &fakeDaemon{}, &fakeLogs{})
	got, err := runtime.Images(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := "juice-shop:latest registry:5000/team/web:v1 web:v2"
	if strings.Join(got, " ") != want {
		t.Fatalf("Images() = %q; want %q", got, want)
	}
}

func TestHasImage(t *testing.T) {
	runtime := newTestRuntime(t, &fakeDaemon{}, &fakeLogs{})
	for name, want := range map[string]bool{
		"registry:5000/team/web:v1": true,
		"missing:v1":                false,
		"bad//name":                 false,
	} {
		if got, err := runtime.HasImage(context.Background(), name); err != nil || got != want {
			t.Errorf("HasImage(%q) = %v, %v; want %v", name, got, err, want)
		}
	}
	// A Docker fault is not the same as a missing image.
	if _, err := runtime.HasImage(context.Background(), "broken"); err == nil {
		t.Error("HasImage() hid a Docker error")
	}
}

func TestRecentOutput(t *testing.T) {
	daemon := &fakeDaemon{existing: map[string]bool{"cyberspace-lab-7": true}}
	runtime := newTestRuntime(t, daemon, nil)

	var out strings.Builder
	state, err := runtime.RecentOutput(context.Background(), "cyberspace-lab-7", 50, &out)
	if err != nil || !state.Running || out.String() != "listening\nwarning\n" || daemon.tail != "50" {
		t.Fatalf("RecentOutput() = %+v, %v, %q (tail %q)", state, err, out.String(), daemon.tail)
	}

	daemon.exited = true
	state, err = runtime.RecentOutput(context.Background(), "cyberspace-lab-7", 50, io.Discard)
	if err != nil || state.Running || state.ExitCode != 3 {
		t.Fatalf("RecentOutput(exited) = %+v, %v", state, err)
	}

	if _, err := runtime.RecentOutput(context.Background(), "cyberspace-lab-8", 50, io.Discard); !errors.Is(err, labs.ErrNotFound) {
		t.Fatalf("RecentOutput(missing) error = %v; want ErrNotFound", err)
	}
	daemon.logsFail = true
	if _, err := runtime.RecentOutput(context.Background(), "cyberspace-lab-7", 50, io.Discard); err == nil || errors.Is(err, labs.ErrNotFound) {
		t.Fatalf("RecentOutput(broken) error = %v", err)
	}
}
