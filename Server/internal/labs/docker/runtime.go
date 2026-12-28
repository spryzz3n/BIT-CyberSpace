// Package docker is the labs.Runtime backed by the local Docker daemon. Each
// lab is one container on an existing macvlan network with a fixed IP, so
// students on the LAN reach it directly.
package docker

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/labs"
)

// Labels mark the containers this platform owns, so orphan cleanup never
// touches anything else running on the host.
const (
	labelManaged  = "cyberspace.managed"
	labelInstance = "cyberspace.lab_instance_id"
)

// Limits on every lab container. Students attack these containers, and they
// share the host with the API and MySQL, so none may exhaust it.
const (
	maxMemoryBytes int64 = 1 << 30       // 1 GiB, enough for a MySQL-backed lab
	maxNanoCPUs    int64 = 1_000_000_000 // one CPU
	maxProcesses   int64 = 512           // stops fork bombs
)

// Docker's own copy of a container's output lives until the container is
// removed. Capping it stops a noisy lab from filling the host's disk.
const (
	maxLogFileSize = "10m"
	maxLogFiles    = "3"
)

// logSaveTimeout bounds saving one container's output, leaving most of the
// engine's operation timeout for the removal itself.
const logSaveTimeout = 15 * time.Second

// hostConfig applies the limits to a new container.
func hostConfig() *container.HostConfig {
	processes := maxProcesses
	return &container.HostConfig{
		Resources: container.Resources{
			Memory: maxMemoryBytes,
			// Equal to Memory, so a lab gets no swap on top of it.
			MemorySwap: maxMemoryBytes,
			NanoCPUs:   maxNanoCPUs,
			PidsLimit:  &processes,
		},
		LogConfig: container.LogConfig{
			Type:   "json-file",
			Config: map[string]string{"max-size": maxLogFileSize, "max-file": maxLogFiles},
		},
	}
}

// LogSaver keeps a container's output after the container is gone.
type LogSaver interface {
	Save(container string, created time.Time, write func(io.Writer) error) error
}

type Runtime struct {
	cli    *client.Client
	logs   LogSaver
	logger *zap.Logger
	// saveTimeout is logSaveTimeout except in tests.
	saveTimeout time.Duration
	// tryDuration is tryDuration except in tests.
	tryDuration time.Duration
}

// New connects to the Docker daemon named by DOCKER_HOST, or the platform
// default socket when it is unset, and checks that it answers. The output of
// every container it removes goes to logs.
func New(ctx context.Context, logs LogSaver, logger *zap.Logger) (*Runtime, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}
	if _, err := cli.Ping(ctx); err != nil {
		_ = cli.Close()
		return nil, fmt.Errorf("reach docker daemon: %w", err)
	}
	return &Runtime{cli: cli, logs: logs, logger: logger, saveTimeout: logSaveTimeout, tryDuration: tryDuration}, nil
}

func (r *Runtime) Close() error {
	return r.cli.Close()
}

// Start creates and starts the container and returns its ID. If starting
// fails, the created container is left behind; the engine removes it.
func (r *Runtime) Start(ctx context.Context, c labs.Container) (string, error) {
	created, err := r.cli.ContainerCreate(ctx,
		&container.Config{
			Image: c.Image,
			Labels: map[string]string{
				labelManaged:  "true",
				labelInstance: strconv.FormatUint(c.InstanceID, 10),
			},
		},
		hostConfig(),
		&network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{
				c.Network: {IPAMConfig: &network.EndpointIPAMConfig{IPv4Address: c.IP.String()}},
			},
		},
		nil,
		c.Name,
	)
	if err != nil {
		return "", fmt.Errorf("create container %s: %w", c.Name, err)
	}

	if err := r.cli.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		return "", fmt.Errorf("start container %s: %w", c.Name, err)
	}
	return created.ID, nil
}

// Remove saves the container's output, then stops and deletes it in one step.
// A container that does not exist is skipped, so it is safe to call at any
// time, as often as needed.
func (r *Runtime) Remove(ctx context.Context, name string) error {
	// Losing a log is better than leaving a lab running and its address
	// taken, so a failed save does not stop the removal.
	if err := r.saveLogs(ctx, name); err != nil {
		r.logger.Warn("Saving lab log failed", zap.String("container", name), zap.Error(err))
	}

	err := r.cli.ContainerRemove(ctx, name, container.RemoveOptions{
		Force:         true,
		RemoveVolumes: true, // images such as MySQL create anonymous volumes
	})
	if err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("remove container %s: %w", name, err)
	}
	return nil
}

// saveLogs copies everything the container printed to the log store.
func (r *Runtime) saveLogs(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, r.saveTimeout)
	defer cancel()

	info, err := r.cli.ContainerInspect(ctx, name)
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect container: %w", err)
	}
	created, err := time.Parse(time.RFC3339Nano, info.Created)
	if err != nil {
		return fmt.Errorf("read container creation time: %w", err)
	}

	output, err := r.cli.ContainerLogs(ctx, info.ID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: true,
	})
	if err != nil {
		return fmt.Errorf("read container output: %w", err)
	}
	defer output.Close()

	return r.logs.Save(name, created, func(w io.Writer) error {
		// Labs run without a terminal, so Docker multiplexes the two streams.
		_, err := stdcopy.StdCopy(w, w, output)
		return err
	})
}

// RecentOutput writes the last lines the container printed to w.
func (r *Runtime) RecentOutput(ctx context.Context, name string, lines int, w io.Writer) (labs.ContainerState, error) {
	info, err := r.cli.ContainerInspect(ctx, name)
	if cerrdefs.IsNotFound(err) {
		return labs.ContainerState{}, labs.ErrNotFound
	}
	if err != nil {
		return labs.ContainerState{}, fmt.Errorf("inspect container %s: %w", name, err)
	}
	output, err := r.cli.ContainerLogs(ctx, info.ID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: true,
		Tail:       strconv.Itoa(lines),
	})
	if cerrdefs.IsNotFound(err) {
		return labs.ContainerState{}, labs.ErrNotFound
	}
	if err != nil {
		return labs.ContainerState{}, fmt.Errorf("read output of %s: %w", name, err)
	}
	defer output.Close()
	if _, err := stdcopy.StdCopy(w, w, output); err != nil {
		return labs.ContainerState{}, fmt.Errorf("read output of %s: %w", name, err)
	}
	var state labs.ContainerState
	if info.State != nil {
		// A container that has not started yet is not a stopped one.
		state = labs.ContainerState{
			Running:  info.State.Running || info.State.Status == container.StateCreated,
			ExitCode: info.State.ExitCode,
		}
	}
	return state, nil
}

// Images returns the name of every tagged image on the host, sorted.
func (r *Runtime) Images(ctx context.Context) ([]string, error) {
	list, err := r.cli.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	names := []string{}
	for _, summary := range list {
		for _, tag := range summary.RepoTags {
			// Replaced builds stay behind as "<none>:<none>".
			if !strings.Contains(tag, "<none>") {
				names = append(names, tag)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// HasImage reports whether a container could be created from name now.
// Creating one never pulls, so the image must already be on the host.
func (r *Runtime) HasImage(ctx context.Context, name string) (bool, error) {
	_, err := r.cli.ImageInspect(ctx, name)
	switch {
	case err == nil:
		return true, nil
	case cerrdefs.IsNotFound(err), cerrdefs.IsInvalidArgument(err):
		return false, nil // no such image, or not a name Docker accepts
	default:
		return false, fmt.Errorf("inspect image %s: %w", name, err)
	}
}

// Managed returns every container carrying the platform label, running or
// not, keyed by name.
func (r *Runtime) Managed(ctx context.Context) (map[string]uint64, error) {
	list, err := r.cli.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: filters.NewArgs(filters.Arg("label", labelManaged+"=true")),
	})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}

	managed := make(map[string]uint64, len(list))
	for _, c := range list {
		instanceID, err := strconv.ParseUint(c.Labels[labelInstance], 10, 64)
		if err != nil || len(c.Names) == 0 {
			continue // not one of ours in a form we understand; leave it alone
		}
		// The API reports names with a leading '/'.
		managed[strings.TrimPrefix(c.Names[0], "/")] = instanceID
	}
	return managed, nil
}
