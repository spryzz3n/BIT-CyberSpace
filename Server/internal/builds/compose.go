package builds

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

// composeNames are the names Docker Compose looks for.
var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

// compose is what a build takes from a compose file.
type compose struct {
	context    string
	dockerfile string
	args       map[string]string
	env        map[string]string
	// ignored lists settings that have no effect here, for the build log.
	ignored []string
}

// The platform decides a lab's name, network, address and restarts, so these
// settings are dropped. Ports in particular are never shown to students:
// finding them can be the task.
var ignoredSettings = []string{
	"image", "container_name", "hostname", "ports", "expose", "restart", "networks", "labels",
}

// refusedSettings explains the settings people are most likely to try. Any
// other unknown setting is refused too: dropping it silently would give
// students a lab that behaves differently from the one that was tested.
var refusedSettings = map[string]string{
	"privileged":   "it would give students control of the server",
	"cap_add":      "extra permissions could give students control of the server",
	"devices":      "labs cannot use the server's devices",
	"security_opt": "labs cannot change the server's protections",
	"network_mode": "labs always use the lab network",
	"pid":          "labs cannot see the server's processes",
	"ipc":          "labs cannot share the server's memory",
	"volumes":      "labs cannot use folders outside their image; copy the files in the Dockerfile",
	"depends_on":   "a lab is a single container",
	"command":      "set it with CMD in the Dockerfile",
	"entrypoint":   "set it with ENTRYPOINT in the Dockerfile",
	"env_file":     "list the values under environment",
}

func parseCompose(file string, raw []byte) (compose, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return compose{}, invalid("%s is not valid YAML", file)
	}
	for _, key := range slices.Sorted(maps.Keys(doc)) {
		switch key {
		case "services", "version", "name", "networks":
		default:
			if !strings.HasPrefix(key, "x-") {
				return compose{}, invalid("%s: %q is not supported", file, key)
			}
		}
	}
	services, _ := doc["services"].(map[string]any)
	if len(services) != 1 {
		return compose{}, invalid("%s must have exactly one service, because a lab is a single container; it has %d", file, len(services))
	}

	out := compose{context: ".", dockerfile: "Dockerfile"}
	for name, value := range services {
		service, _ := value.(map[string]any)
		if service["build"] == nil {
			return compose{}, invalid("%s: service %q needs a build setting", file, name)
		}
		for _, key := range slices.Sorted(maps.Keys(service)) {
			var err error
			switch {
			case key == "build":
				err = out.readBuild(service[key])
			case key == "environment":
				out.env, err = pairs(service[key])
			case slices.Contains(ignoredSettings, key):
				out.ignored = append(out.ignored, key)
			case strings.HasPrefix(key, "x-"):
			case refusedSettings[key] != "":
				err = fmt.Errorf("not allowed: %s", refusedSettings[key])
			default:
				err = fmt.Errorf("not supported")
			}
			if err != nil {
				return compose{}, invalid("%s: %q is %v", file, key, err)
			}
		}
	}
	for key, value := range out.env {
		// The value becomes an ENV line of the Dockerfile, where these
		// characters would change its meaning.
		if !envName.MatchString(key) || strings.ContainsAny(value, "$\r\n\x00") {
			return compose{}, invalid("%s: the environment value %q must be a single line without $; set it in the Dockerfile instead", file, key)
		}
	}
	return out, nil
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// readBuild accepts "build: ./web" and the long form.
func (c *compose) readBuild(value any) error {
	switch build := value.(type) {
	case string:
		c.context = build
		return nil
	case map[string]any:
		for key, v := range build {
			text, isText := v.(string)
			switch {
			case key == "context" && isText:
				c.context = text
			case key == "dockerfile" && isText:
				c.dockerfile = text
			case key == "args":
				args, err := pairs(v)
				if err != nil {
					return err
				}
				c.args = args
			default:
				return fmt.Errorf("limited to context, dockerfile and args; %q is not supported", key)
			}
		}
		return nil
	default:
		return fmt.Errorf("not a folder")
	}
}

// pairs reads Compose's two ways to write settings: a map, or a list of
// "KEY=value".
func pairs(value any) (map[string]string, error) {
	out := map[string]string{}
	switch v := value.(type) {
	case nil:
	case map[string]any:
		for key, item := range v {
			switch item.(type) {
			case string, bool, int, int64, uint64, float64:
				out[key] = fmt.Sprint(item)
			default:
				return nil, fmt.Errorf("missing a plain value for %q", key)
			}
		}
	case []any:
		for _, item := range v {
			text, _ := item.(string)
			key, val, ok := strings.Cut(text, "=")
			if !ok {
				return nil, fmt.Errorf("missing a value for %q", text)
			}
			out[key] = val
		}
	default:
		return nil, fmt.Errorf("neither a map nor a list")
	}
	return out, nil
}

// envLines are Dockerfile instructions setting env, in a fixed order so an
// unchanged build stays cached.
func envLines(env map[string]string) string {
	var b strings.Builder
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	for _, key := range slices.Sorted(maps.Keys(env)) {
		fmt.Fprintf(&b, "\nENV %s=\"%s\"", key, escape.Replace(env[key]))
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	return b.String()
}
