package initialization_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	i "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

// Fault probes exercise orchestration boundaries. Concrete persistence and
// original filesystem differential tests live alongside these tests; these
// probes are not production owner implementations or complete Init evidence.
type preparation struct {
	events *[]string
	err    error
	adopt  bool
}

func (p *preparation) Prepare(ctx context.Context, adopt bool) error {
	*p.events = append(*p.events, "prepare")
	p.adopt = adopt
	return p.err
}

type detector struct {
	events    *[]string
	installed map[string]bool
}

func (d detector) Installed(ctx context.Context, cli string) bool {
	*d.events = append(*d.events, "detect:"+cli)
	return d.installed[cli]
}

type memoryProbe struct {
	actual *i.CanonicalMemory
	events *[]string
	fail   string
}

var fault = errors.New("owned phase failure")

func (m memoryProbe) InitializeWorkspace(ctx context.Context) (bool, error) {
	*m.events = append(*m.events, "workspace")
	if m.fail == "workspace" {
		return false, fault
	}
	return m.actual.InitializeWorkspace(ctx)
}
func (m memoryProbe) RebuildSkillIndex(ctx context.Context) (int, error) {
	*m.events = append(*m.events, "index")
	if m.fail == "index" {
		return 0, fault
	}
	return m.actual.RebuildSkillIndex(ctx)
}
func (m memoryProbe) EnsureWorkspaceMemory(ctx context.Context) error {
	*m.events = append(*m.events, "memory")
	if m.fail == "memory" {
		return fault
	}
	return m.actual.EnsureWorkspaceMemory(ctx)
}

type failingStep struct {
	events  *[]string
	request *i.Request
}

type missingToolStep struct{}

func (missingToolStep) Apply(context.Context, i.Request) error {
	return &i.MissingOwner{Operation: "compression tools"}
}

type declineTools struct{}

func (declineTools) Confirm(context.Context, string) (string, error) { return "n", nil }

func TestDefaultNativeCompressionDeclineStillReachesActualMarkers(t *testing.T) {
	c, _, _ := config(t)
	c.Compression = nil
	c.ToolConsent = declineTools{}
	c.Agent = "codex"
	service, err := i.New(c)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	report, err := service.Run(context.Background(), l.Options{})
	var incomplete *i.Incomplete
	if !errors.As(err, &incomplete) || report.Complete {
		t.Fatal("unbound owners became complete", report, err)
	}
	if got := string(read(t, filepath.Join(c.Workspace, "AGENTS.md"))); got != i.Marker+"\n" {
		t.Fatal("default native tool phase failed to reach actual marker", got)
	}
	if len(report.Markers) != 1 || report.Markers[0].Action != "created" {
		t.Fatal(report.Markers)
	}
}

func (s failingStep) Apply(ctx context.Context, r i.Request) error {
	*s.events = append(*s.events, "compression")
	*s.request = r
	return fault
}
func config(t *testing.T) (i.Config, *[]string, *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	events := []string{}
	var out bytes.Buffer
	c := i.Config{InstallRoot: filepath.Join(root, "runtime"), Workspace: filepath.Join(root, "project"), Home: filepath.Join(root, "home"), Environment: map[string]string{}, Output: &out, Warning: &out}
	if err := os.MkdirAll(c.Workspace, 0700); err != nil {
		t.Fatal(err)
	}
	c.Workflow = &preparation{events: &events}
	c.Compression = missingToolStep{}
	c.Detector = detector{events: &events, installed: map[string]bool{"codex": true}}
	c.Memory = memoryProbe{actual: memory(t, c.Workspace, nil), events: &events}
	return c, &events, &out
}
func TestInitializationReachesActualMemoryAndStopsAtMissingCompression(t *testing.T) {
	c, events, out := config(t)
	s, err := i.New(c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	report, err := s.Run(context.Background(), l.Options{Client: "all", AdoptLegacySuperpowers: true})
	var missing *i.MissingOwner
	if !errors.As(err, &missing) || missing.Operation != "compression tools" || report.Complete {
		t.Fatal(report, err)
	}
	if !reflect.DeepEqual(report.Agents, []string{"codex"}) {
		t.Fatal("default all was confused with explicit --all", report.Agents)
	}
	expected := []string{"prepare"}
	for _, a := range i.Agents {
		expected = append(expected, "detect:"+a.CLI)
	}
	expected = append(expected, "workspace", "index", "memory")
	if !reflect.DeepEqual(*events, expected) {
		t.Fatal(*events, expected)
	}
	for _, file := range []string{".aios/workspace/meta.json", ".aios/workspace/active-skills.json", ".aios/context-db/sessions/workspace-memory--default/meta.json"} {
		if _, err = os.Stat(filepath.Join(c.Workspace, file)); err != nil {
			t.Fatal("actual canonical persistence missing", file, err)
		}
	}
	for _, file := range []string{"AGENTS.md", ".aios/context-db/manifest.json", ".aios/workspaces.json"} {
		if _, err = os.Stat(filepath.Join(c.Workspace, file)); !os.IsNotExist(err) {
			t.Fatal("initializer invented or prematurely wrote state", file, err)
		}
	}
	if strings.Contains(out.String(), "Done.") {
		t.Fatal("missing composition reported Done")
	}
	if !c.Workflow.(*preparation).adopt {
		t.Fatal("adoption option lost")
	}
}
func TestInitializationExplicitAllAndConsentReachFatalToolPhase(t *testing.T) {
	c, events, _ := config(t)
	c.All = true
	c.YesHeadroomMCP = true
	c.PiCompatSelfHeal = true
	var request i.Request
	c.Compression = failingStep{events: events, request: &request}
	s, err := i.New(c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	report, err := s.Run(context.Background(), l.Options{Yes: true})
	if !errors.Is(err, fault) || report.Complete {
		t.Fatal(report, err)
	}
	all := []string{}
	for _, a := range i.Agents {
		all = append(all, a.ID)
	}
	if !reflect.DeepEqual(report.Agents, all) || !reflect.DeepEqual(request.Agents, all) {
		t.Fatal("explicit all selection changed", report.Agents)
	}
	if !request.YesCompressionTools || !request.YesHeadroomMCP || !request.PiCompatSelfHeal {
		t.Fatal("explicit consent fields lost", request)
	}
	if !reflect.DeepEqual(*events, []string{"prepare", "workspace", "index", "memory", "compression"}) {
		t.Fatal("all invoked detector or changed source phase order", *events)
	}
	if _, err = os.Stat(filepath.Join(c.Workspace, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatal("compression failure reached markers", err)
	}
}
func TestInitializationFailurePropagationAndOptionalMemoryWarning(t *testing.T) {
	for _, phase := range []string{"prepare", "workspace", "index", "memory"} {
		t.Run(phase, func(t *testing.T) {
			c, events, out := config(t)
			c.Agent = "codex"
			if phase == "prepare" {
				c.Workflow.(*preparation).err = fault
			} else {
				p := c.Memory.(memoryProbe)
				p.fail = phase
				c.Memory = p
			}
			s, err := i.New(c)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			report, err := s.Run(context.Background(), l.Options{})
			if phase == "memory" {
				var missing *i.MissingOwner
				if !errors.As(err, &missing) || missing.Operation != "compression tools" || !strings.Contains(out.String(), "workspace memory init skipped: owned phase failure") {
					t.Fatal("optional Care failure became fatal or hidden", report, err, out.String())
				}
			} else if !errors.Is(err, fault) {
				t.Fatal("source failure was swallowed", phase, report, err)
			}
			if report.Complete || strings.Contains(out.String(), "Done.") {
				t.Fatal("failure reported complete")
			}
			if phase == "prepare" && !reflect.DeepEqual(*events, []string{"prepare"}) {
				t.Fatal("preparation failure entered later phase", *events)
			}
		})
	}
}
func TestInitializationNoAgentsPreviewAndCancellationDoNotWrite(t *testing.T) {
	for _, mode := range []string{"no-agents", "preview", "cancelled", "invalid-agent"} {
		t.Run(mode, func(t *testing.T) {
			c, events, out := config(t)
			c.Detector = detector{events: events, installed: map[string]bool{}}
			if mode == "invalid-agent" {
				c.Agent = "workbuddy"
			}
			s, err := i.New(c)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx := context.Background()
			if mode == "cancelled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			report, err := s.Run(ctx, l.Options{DryRun: mode == "preview"})
			switch mode {
			case "no-agents":
				if err != nil || !report.Complete {
					t.Fatal(report, err)
				}
			case "preview":
				if err != nil || len(*events) != 0 {
					t.Fatal(report, err, *events)
				}
			case "cancelled":
				if !errors.Is(err, context.Canceled) || len(*events) != 0 {
					t.Fatal(report, err, *events)
				}
			case "invalid-agent":
				if err == nil || len(*events) != 0 {
					t.Fatal(report, err, *events)
				}
			}
			entries, err := os.ReadDir(c.Workspace)
			if err != nil || len(entries) != 0 {
				t.Fatal("nonmutating path wrote workspace", entries, err)
			}
			if strings.Contains(out.String(), "Done.") {
				t.Fatal("nonmutating path reported Done")
			}
		})
	}
}
