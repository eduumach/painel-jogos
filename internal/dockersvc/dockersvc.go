package dockersvc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

type Client struct {
	cli *client.Client
}

func New() (*Client, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	return &Client{cli: cli}, nil
}

func (c *Client) Close() error { return c.cli.Close() }

func (c *Client) Version(ctx context.Context) (string, error) {
	v, err := c.cli.ServerVersion(ctx)
	if err != nil {
		return "", err
	}
	return v.Version, nil
}

type HostInfo struct {
	MemoryTotalMB float64
	CPUs          int
	OSType        string
}

func (c *Client) Info(ctx context.Context) (HostInfo, error) {
	i, err := c.cli.Info(ctx)
	if err != nil {
		return HostInfo{}, err
	}
	return HostInfo{
		MemoryTotalMB: float64(i.MemTotal) / (1024 * 1024),
		CPUs:          i.NCPU,
		OSType:        i.OSType,
	}, nil
}

type Spec struct {
	Name    string
	Image   string
	Env     map[string]string
	Binds   []string
	Network string
	Command []string
	Labels  map[string]string
	TTY     bool
}

type State struct {
	Exists     bool
	ID         string
	Status     string
	Running    bool
	StartedAt  time.Time
	FinishedAt time.Time
	ExitCode   int
	IP         string
	Image      string
}

func (c *Client) Inspect(ctx context.Context, name string) (State, error) {
	j, err := c.cli.ContainerInspect(ctx, name)
	if err != nil {
		if client.IsErrNotFound(err) {
			return State{}, nil
		}
		return State{}, err
	}
	e := State{Exists: true, ID: j.ID}
	if j.State != nil {
		e.Status = j.State.Status
		e.Running = j.State.Running
		e.ExitCode = j.State.ExitCode
		if t, err := time.Parse(time.RFC3339Nano, j.State.StartedAt); err == nil {
			e.StartedAt = t
		}
		if t, err := time.Parse(time.RFC3339Nano, j.State.FinishedAt); err == nil {
			e.FinishedAt = t
		}
	}
	if j.Config != nil {
		e.Image = j.Config.Image
	}
	if j.NetworkSettings != nil {
		for _, n := range j.NetworkSettings.Networks {
			if n != nil && n.IPAddress != "" {
				e.IP = n.IPAddress
				break
			}
		}
	}
	return e, nil
}

func (c *Client) EnsureNetwork(ctx context.Context, name string) error {
	if _, err := c.cli.NetworkInspect(ctx, name, network.InspectOptions{}); err == nil {
		return nil
	} else if !client.IsErrNotFound(err) {
		return err
	}
	_, err := c.cli.NetworkCreate(ctx, name, network.CreateOptions{Driver: "bridge"})
	if err != nil && strings.Contains(err.Error(), "already exists") {
		return nil
	}
	return err
}

func (c *Client) Ensure(ctx context.Context, s Spec) (bool, error) {
	state, err := c.Inspect(ctx, s.Name)
	if err != nil {
		return false, err
	}
	if state.Exists {
		return false, nil
	}
	if s.Network != "" {
		if err := c.EnsureNetwork(ctx, s.Network); err != nil {
			return false, fmt.Errorf("garantir rede %s: %w", s.Network, err)
		}
	}

	var env []string
	for k, v := range s.Env {
		env = append(env, k+"="+v)
	}
	cfg := &container.Config{
		Image:     s.Image,
		Env:       env,
		Cmd:       s.Command,
		Labels:    s.Labels,
		Tty:       s.TTY,
		OpenStdin: s.TTY,
	}
	hostCfg := &container.HostConfig{
		Binds:         s.Binds,
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyDisabled},
	}
	var networks *network.NetworkingConfig
	if s.Network != "" {
		networks = &network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{s.Network: {}},
		}
	}

	_, err = c.cli.ContainerCreate(ctx, cfg, hostCfg, networks, nil, s.Name)
	if err != nil && (client.IsErrNotFound(err) || strings.Contains(err.Error(), "No such image")) {
		if perr := c.PullImage(ctx, s.Image); perr != nil {
			return false, fmt.Errorf("baixar imagem %s: %w", s.Image, perr)
		}
		_, err = c.cli.ContainerCreate(ctx, cfg, hostCfg, networks, nil, s.Name)
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (c *Client) PullImage(ctx context.Context, ref string) error {
	r, err := c.cli.ImagePull(ctx, ref, image.PullOptions{})
	if err != nil {
		return err
	}
	defer r.Close()
	// The pull is only finished once the stream is drained.
	_, err = io.Copy(io.Discard, r)
	return err
}

func (c *Client) Start(ctx context.Context, name string) error {
	return c.cli.ContainerStart(ctx, name, container.StartOptions{})
}

func (c *Client) Stop(ctx context.Context, name string, timeoutSeconds int) error {
	return c.cli.ContainerStop(ctx, name, container.StopOptions{Timeout: &timeoutSeconds})
}

func (c *Client) Restart(ctx context.Context, name string, timeoutSeconds int) error {
	return c.cli.ContainerRestart(ctx, name, container.StopOptions{Timeout: &timeoutSeconds})
}

func (c *Client) Remove(ctx context.Context, name string) error {
	err := c.cli.ContainerRemove(ctx, name, container.RemoveOptions{Force: true})
	if err != nil && client.IsErrNotFound(err) {
		return nil
	}
	return err
}

// Docker multiplexes the log stream with a binary header per chunk unless the
// container was created with a TTY. Without demultiplexing it, the log shows
// up as garbage on screen.
func (c *Client) hasTTY(ctx context.Context, name string) bool {
	j, err := c.cli.ContainerInspect(ctx, name)
	if err != nil || j.Config == nil {
		return false
	}
	return j.Config.Tty
}

func (c *Client) Logs(ctx context.Context, name string, lines int) ([]string, error) {
	tty := c.hasTTY(ctx, name)
	r, err := c.cli.ContainerLogs(ctx, name, container.LogsOptions{
		ShowStdout: true, ShowStderr: true, Tail: fmt.Sprint(lines),
	})
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var raw io.Reader = r
	if !tty {
		var stdout, stderr bytes.Buffer
		if _, err := stdcopy.StdCopy(&stdout, &stderr, r); err != nil && err != io.EOF {
			return nil, err
		}
		stdout.Write(stderr.Bytes())
		raw = &stdout
	}

	sc := bufio.NewScanner(raw)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var out []string
	for sc.Scan() {
		out = append(out, clean(sc.Text()))
	}
	return out, sc.Err()
}

func (c *Client) FollowLogs(ctx context.Context, name string, since time.Time) (io.ReadCloser, error) {
	tty := c.hasTTY(ctx, name)
	r, err := c.cli.ContainerLogs(ctx, name, container.LogsOptions{
		ShowStdout: true, ShowStderr: true, Follow: true, Tail: "0",
		Since: since.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return nil, err
	}
	if tty {
		return r, nil
	}
	pr, pw := io.Pipe()
	go func() {
		_, err := stdcopy.StdCopy(pw, pw, r)
		_ = r.Close()
		_ = pw.CloseWithError(err)
	}()
	return readerWithClose{Reader: pr, closeFn: func() error {
		_ = pr.Close()
		return r.Close()
	}}, nil
}

type readerWithClose struct {
	io.Reader
	closeFn func() error
}

func (l readerWithClose) Close() error { return l.closeFn() }

type rawStats struct {
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
}

func (c *Client) MemoryMB(ctx context.Context, name string) (float64, error) {
	resp, err := c.cli.ContainerStatsOneShot(ctx, name)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var s rawStats
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return 0, err
	}
	used := s.MemoryStats.Usage
	for _, k := range []string{"inactive_file", "total_inactive_file", "cache"} {
		if v, ok := s.MemoryStats.Stats[k]; ok {
			if v <= used {
				used -= v
			}
			break
		}
	}
	return float64(used) / (1024 * 1024), nil
}

func clean(s string) string {
	s = strings.TrimRight(s, "\r\n")
	return s
}

// Recreate destroys and rebuilds the container from the spec, keeping the
// binds and therefore the game world. It is a first-class operation because
// changing a mod, a loader or the game version means changing an environment
// variable, and those only apply when the container is created.
func (c *Client) Recreate(ctx context.Context, s Spec, timeoutSeconds int) error {
	state, err := c.Inspect(ctx, s.Name)
	if err != nil {
		return err
	}
	if state.Exists {
		if state.Running {
			if err := c.Stop(ctx, s.Name, timeoutSeconds); err != nil {
				return fmt.Errorf("parar antes de recriar: %w", err)
			}
		}
		if err := c.Remove(ctx, s.Name); err != nil {
			return fmt.Errorf("remover container antigo: %w", err)
		}
	}
	if _, err := c.Ensure(ctx, s); err != nil {
		return fmt.Errorf("criar container novo: %w", err)
	}
	return nil
}
