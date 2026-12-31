package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type sinOptions struct {
	modelPath, command       string
	port, context, branchMiB int
	pipeline, forgeLink      bool
	sources                  sourcePaths
}

func (s *sinOptions) register(flags *flag.FlagSet) {
	flags.StringVar(&s.modelPath, "sin-model", "", "use local SIN with this GGUF file")
	flags.BoolVar(&s.pipeline, "sin-pipeline", false, "use SIN hybrid pipeline with -sin-model (4096 or 16384 context, no branch cache)")
	flags.BoolVar(&s.forgeLink, "sin-forgelink", false, "use experimental SIN system-prefix reuse and Quad prefill (requires -sin-pipeline)")
	flags.Func("sin-source", "trusted workspace-relative text file (repeat in dependency order; requires -sin-forgelink)", s.sources.add)
	flags.StringVar(&s.command, "sin-command", "", "SIN executable (default ~/projects/sin/sin)")
	flags.IntVar(&s.port, "sin-port", 8090, "SIN loopback port")
	flags.IntVar(&s.context, "sin-ctx", 4096, "SIN context tokens")
	flags.IntVar(&s.branchMiB, "sin-branch-mib", 64, "SIN branch cache in MiB (0 disables)")
}

func (s sinOptions) enabled() bool        { return s.modelPath != "" }
func (s sinOptions) completionLimit() int { return min(4096, s.context/8) }

func (c *appConfig) configureSIN(flags *flag.FlagSet) error {
	s := c.sin
	var branchSet bool
	var requested, conflict string
	flags.Visit(func(f *flag.Flag) {
		if strings.HasPrefix(f.Name, "sin-") {
			requested = f.Name
		}
		switch f.Name {
		case "sin-branch-mib":
			branchSet = true
		case "model", "base-url", "health-url", "server-command", "seed":
			conflict = f.Name
		}
	})
	if requested == "" {
		return nil
	}
	if !s.enabled() {
		return errors.New("SIN options require -sin-model PATH")
	}
	if conflict != "" {
		return fmt.Errorf("-%s cannot be combined with -sin-model", conflict)
	}
	if s.port < 1 || s.port > 65535 || s.context < 4096 || s.context > 16384 || s.branchMiB < 0 || s.branchMiB > 4096 {
		return errors.New("SIN requires port 1-65535, context 4096-16384 and branch MiB 0-4096")
	}
	if len(s.sources) != 0 && !s.forgeLink {
		return errors.New("-sin-source requires -sin-forgelink")
	}
	if s.forgeLink && !s.pipeline {
		return errors.New("-sin-forgelink requires -sin-pipeline")
	}
	if s.pipeline {
		if (s.context != 4096 && s.context != 16384) || (branchSet && s.branchMiB != 0) {
			return errors.New("-sin-pipeline requires -sin-ctx=4096 or 16384 and -sin-branch-mib=0")
		}
		c.sin.branchMiB = 0
	}
	path, err := filepath.Abs(s.modelPath)
	if err != nil {
		return fmt.Errorf("resolve SIN model path: %w", err)
	}
	// SIN advertises Path(path).resolve().stem, including for symlink aliases.
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("resolve SIN model: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat SIN model: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("-sin-model must name a regular file")
	}
	if s.command == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("locate SIN checkout: %w", err)
		}
		s.command = filepath.Join(home, "projects", "sin", "sin")
	}
	port := strconv.Itoa(s.port)
	endpoint := "http://127.0.0.1:" + port
	c.baseURL, c.healthURL = endpoint+"/v1", endpoint+"/health"
	c.model = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	c.serverCommand = s.command
	if s.pipeline {
		tile := "16"
		if s.forgeLink {
			tile = "128"
		}
		c.serverArgs = []string{"pipeline", path, "--serve", port, "--ctx", strconv.Itoa(s.context), "--tools", "--mtp", "--tile", tile, "--width", "3", "--draft-vocab", "65536", "--prefix-cache"}
		if s.forgeLink {
			c.serverArgs = append(c.serverArgs, "--quad", "--forgelink")
		}
	} else {
		c.serverArgs = []string{"qwen", path, "--serve", port, "--ctx", strconv.Itoa(s.context), "--branch-mib", strconv.Itoa(s.branchMiB)}
	}
	return nil
}

func rejectSINRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
