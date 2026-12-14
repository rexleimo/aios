package compression

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
)

type Service struct{ config Config }

func New(c Config) (*Service, error) {
	if c.Home == "" {
		var err error
		c.Home, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}
	if c.Workspace == "" {
		var err error
		c.Workspace, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	if c.Platform == "" {
		c.Platform = runtime.GOOS
		if c.Platform == "windows" {
			c.Platform = "win32"
		}
	}
	if c.Arch == "" {
		c.Arch = runtime.GOARCH
	}
	env := map[string]string{}
	assign := func(key, value string) {
		if c.Platform == "win32" && strings.EqualFold(key, "PATH") {
			key = "PATH"
		}
		env[key] = value
	}
	if c.Environment == nil {
		for _, pair := range os.Environ() {
			if key, value, ok := strings.Cut(pair, "="); ok {
				assign(key, value)
			}
		}
	} else {
		for key, value := range c.Environment {
			assign(key, value)
		}
	}
	c.Environment = env
	if c.Output == nil {
		c.Output = io.Discard
	}
	if c.Executor == nil {
		c.Executor = &NativeExecutor{Environment: c.Environment, Workspace: c.Workspace, Output: c.Output}
	}
	return &Service{config: c}, nil
}
func (s *Service) log(format string, args ...any) { fmt.Fprintf(s.config.Output, format+"\n", args...) }
func initialMCP(agents []string, consent bool) map[string]string {
	result := map[string]string{"gemini-cli": "not-detected", "hermes-agent": "not-detected", "grok-build": "not-detected"}
	for _, agent := range agents {
		id := ""
		switch agent {
		case "gemini":
			id = "gemini-cli"
		case "hermes":
			id = "hermes-agent"
		case "grok":
			id = "grok-build"
		}
		if id != "" {
			result[id] = "pending-consent"
			if consent {
				result[id] = "pending-smoke"
			}
		}
	}
	return result
}
func (s *Service) headroom(ctx context.Context, result *Result, o Options) error {
	headroom, err := s.ensureHeadroom(ctx, o.DryRun)
	if err != nil {
		return err
	}
	result.Headroom = headroom.Status
	if !o.DryRun && headroom.Status == "installed" && headroom.Executable != "" {
		if s.config.HeadroomMCP == nil {
			return &MissingOwner{Operation: "Headroom MCP registrations"}
		}
		mode := s.config.Environment["AIOS_HEADROOM_MCP"]
		if mode == "" {
			mode = "auto"
		}
		result.HeadroomMCP, err = s.config.HeadroomMCP.Register(ctx, Registration{Agents: o.Agents, HeadroomPath: headroom.Executable, Consent: o.YesHeadroomMCP, Mode: mode})
		return err
	}
	return nil
}

const InstallNotice = "社区 Token 压缩工具安装确认：RTK https://github.com/rtk-ai/rtk；Caveman https://github.com/JuliusBrussee/caveman。两者均本地运行，不发送数据到外部服务。--yes-compression-tools 可跳过确认。"

func (s *Service) Ensure(ctx context.Context, o Options) (result Result, err error) {
	if err = ctx.Err(); err != nil {
		return result, err
	}
	rtk, err := s.installed(ctx, "rtk")
	if err != nil {
		var timeout *ProbeTimeout
		if errors.As(err, &timeout) {
			result = Result{RTK: "inconclusive", Caveman: "missing", Headroom: "missing", HeadroomMCP: initialMCP(o.Agents, o.YesHeadroomMCP)}
			if s.cavemanInstalled() {
				result.Caveman = "installed"
			}
			return result, err
		}
		return result, err
	}
	caveman := s.cavemanInstalled()
	result = Result{RTK: "missing", Caveman: "missing", Headroom: "missing", HeadroomMCP: initialMCP(o.Agents, o.YesHeadroomMCP)}
	if rtk {
		result.RTK = "installed"
	}
	if caveman {
		result.Caveman = "installed"
	}
	if o.DryRun {
		err = s.headroom(ctx, &result, o)
		return result, err
	}
	if rtk && caveman {
		if err = s.headroom(ctx, &result, o); err != nil {
			return result, err
		}
		if len(o.Agents) > 0 {
			err = s.initRTK(ctx, o.Agents)
		}
		return result, err
	}
	if !o.YesCompressionTools {
		s.log("%s", InstallNotice)
		if s.config.Consent == nil {
			return result, &MissingOwner{Operation: "interactive compression consent"}
		}
		answer, e := s.config.Consent.Confirm(ctx, "是否自动安装 RTK + Caveman？(y/N) ")
		if e != nil {
			return result, e
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "y" && answer != "yes" {
			s.log("  跳过压缩工具安装。")
			return result, nil
		}
	}
	if !rtk {
		ok, e := s.installRTK(ctx)
		if e != nil {
			return result, e
		}
		result.RTK = "failed"
		if ok {
			result.RTK = "installed"
			if len(o.Agents) > 0 {
				if err = s.initRTK(ctx, o.Agents); err != nil {
					return result, err
				}
			}
		}
	} else if len(o.Agents) > 0 {
		if err = s.initRTK(ctx, o.Agents); err != nil {
			return result, err
		}
	}
	if !caveman {
		ok, e := s.installCaveman(ctx)
		if e != nil {
			return result, e
		}
		result.Caveman = "failed"
		if ok {
			result.Caveman = "installed"
		}
	}
	err = s.headroom(ctx, &result, o)
	s.log("RTK: %s; Caveman: %s; Headroom: %s", result.RTK, result.Caveman, result.Headroom)
	return result, err
}
