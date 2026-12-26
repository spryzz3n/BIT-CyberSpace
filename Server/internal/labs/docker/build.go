package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/build"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/pkg/stdcopy"

	"github.com/G6kco/CyberSpace/internal/builds"
)

// labelBuilt marks images built here. It must differ from labelManaged:
// containers inherit their image's labels, and the engine removes managed
// containers it does not know.
const labelBuilt = "cyberspace.built"

// Limits on a build, which runs the uploaded Dockerfile's commands.
const (
	buildMemoryBytes int64 = 2 << 30 // 2 GiB
	buildCPUPeriod   int64 = 100_000
	buildCPUQuota    int64 = 2 * buildCPUPeriod // two CPUs
)

// A finished image must keep running this long.
const tryDuration = 5 * time.Second

// terminalCodes are the colours programs print, unreadable in a web page.
var terminalCodes = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// Build runs Docker's classic builder, because BuildKit ignores the memory
// and CPU limits.
func (r *Runtime) Build(ctx context.Context, spec builds.Spec, tar io.Reader, log io.Writer) error {
	args := make(map[string]*string, len(spec.Args))
	for name, value := range spec.Args {
		args[name] = &value
	}
	response, err := r.cli.ImageBuild(ctx, tar, build.ImageBuildOptions{
		Version:     build.BuilderV1,
		Tags:        []string{spec.Image},
		Dockerfile:  spec.Dockerfile,
		BuildArgs:   args,
		Labels:      map[string]string{labelBuilt: "true"},
		Remove:      true,
		ForceRemove: true,
		Memory:      buildMemoryBytes,
		MemorySwap:  buildMemoryBytes,
		CPUPeriod:   buildCPUPeriod,
		CPUQuota:    buildCPUQuota,
	})
	if err != nil {
		return fmt.Errorf("start the build: %w", err)
	}
	defer response.Body.Close()
	return copyBuildOutput(response.Body, log)
}

// copyBuildOutput turns Docker's JSON messages into a plain log. A failed
// build still answers 200, with the error as its last message.
func copyBuildOutput(body io.Reader, log io.Writer) error {
	decoder := json.NewDecoder(body)
	for {
		var message struct {
			Stream   string `json:"stream"`
			Status   string `json:"status"`
			ID       string `json:"id"`
			Progress string `json:"progress"`
			Error    string `json:"error"`
		}
		err := decoder.Decode(&message)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the build output: %w", err)
		}
		switch {
		case message.Error != "":
			text := terminalCodes.ReplaceAllString(message.Error, "")
			fmt.Fprintf(log, "\n%s\n", text)
			return errors.New(text)
		case message.Stream != "":
			_, _ = io.WriteString(log, terminalCodes.ReplaceAllString(message.Stream, ""))
		case message.Status != "" && message.Progress == "": // not every download tick
			fmt.Fprintln(log, strings.TrimPrefix(message.ID+": "+message.Status, ": "))
		}
	}
}

// tryName is the container that tries an image; the build number after the
// colon makes it unique.
func tryName(name string) string {
	return "cyberspace-try-" + name[strings.LastIndexByte(name, ':')+1:]
}

// TryImage starts the image with a lab's limits and no network, and fails
// unless it is still running after a few seconds.
func (r *Runtime) TryImage(ctx context.Context, imageName string, log io.Writer) error {
	name := tryName(imageName)
	if err := r.removeTry(ctx, name); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), logSaveTimeout)
		defer cancel()
		_ = r.removeTry(cleanup, name)
	}()

	host := hostConfig()
	host.NetworkMode = "none"
	created, err := r.cli.ContainerCreate(ctx, &container.Config{Image: imageName}, host, nil, nil, name)
	if err != nil {
		return fmt.Errorf("the image could not be started: %w", err)
	}
	if err := r.cli.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("the image could not be started: %w", err)
	}

	deadline := time.After(r.tryDuration)
	tick := time.NewTicker(r.tryDuration / 10)
	defer tick.Stop()
	for last := false; ; {
		info, err := r.cli.ContainerInspect(ctx, created.ID)
		if err != nil {
			return fmt.Errorf("check the started image: %w", err)
		}
		if !info.State.Running {
			r.copyTryOutput(ctx, created.ID, log)
			return fmt.Errorf("the lab stopped by itself right after starting (exit code %d); see the end of the log", info.State.ExitCode)
		}
		if last {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			last = true
		case <-tick.C:
		}
	}
}

func (r *Runtime) copyTryOutput(ctx context.Context, id string, log io.Writer) {
	output, err := r.cli.ContainerLogs(ctx, id, container.LogsOptions{ShowStdout: true, ShowStderr: true, Tail: "100"})
	if err != nil {
		return
	}
	defer output.Close()
	_, _ = stdcopy.StdCopy(log, log, output)
}

func (r *Runtime) removeTry(ctx context.Context, name string) error {
	err := r.cli.ContainerRemove(ctx, name, container.RemoveOptions{Force: true, RemoveVolumes: true})
	if err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("remove container %s: %w", name, err)
	}
	return nil
}

// RemoveImage deletes an image built here and what TryImage left of it.
func (r *Runtime) RemoveImage(ctx context.Context, name string) error {
	if err := r.removeTry(ctx, tryName(name)); err != nil {
		return err
	}
	_, err := r.cli.ImageRemove(ctx, name, image.RemoveOptions{PruneChildren: true})
	if err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("remove image %s: %w", name, err)
	}
	return nil
}
