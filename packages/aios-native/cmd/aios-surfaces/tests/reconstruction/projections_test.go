package reconstruction_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
)

type metadataFaultStore struct {
	filesystem.ProjectionStore
	metadata, target string
	forward          []byte
	failed           bool
}

type projectionEditBarrier struct {
	filesystem.ProjectionStore
	file    string
	didEdit bool
}

func (store *projectionEditBarrier) Write(ctx context.Context, file string, raw []byte) error {
	if file == store.file && !store.didEdit {
		store.didEdit = true
		if err := os.WriteFile(file, []byte("caller edit after render\n"), 0600); err != nil {
			return err
		}
	}
	return store.ProjectionStore.Write(ctx, file, raw)
}
func TestProjectionCheckedWritePreservesConcurrentCallerEdit(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(file, []byte("# original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &projectionEditBarrier{file: file}
	_, err := (&p.Service{Files: store}).Apply(context.Background(), p.Request{RootDir: root, Client: "codex", Tier: "deep", MetadataPath: filepath.Join(root, "meta.json"), Operations: []p.Operation{{Kind: "markdown-block", TargetPath: "AGENTS.md", Content: v.NewString("owned instructions")}}})
	if err == nil || !strings.Contains(err.Error(), "did not commit") || !strings.Contains(err.Error(), "compensation conflict") {
		t.Fatalf("stale write became success or rollback erased caller edit: %v", err)
	}
	if string(mustRead(t, file)) != "caller edit after render\n" {
		t.Fatal("caller edit overwritten")
	}
	if _, err := os.Stat(filepath.Join(root, "meta.json")); !os.IsNotExist(err) {
		t.Fatal("uncommitted projection gained metadata")
	}
}

type projectionCancelBarrier struct {
	filesystem.ProjectionStore
	metadata string
	cancel   context.CancelFunc
}

func (store projectionCancelBarrier) Write(ctx context.Context, file string, raw []byte) error {
	if file == store.metadata {
		store.cancel()
		return syscall.EIO
	}
	return store.ProjectionStore.Write(ctx, file, raw)
}
func TestProjectionCancellationStillCompensatesOwnedBytes(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "AGENTS.md")
	original := []byte("# original caller\n")
	if err := os.WriteFile(file, original, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	metadata := filepath.Join(root, "meta.json")
	_, err := (&p.Service{Files: projectionCancelBarrier{metadata: metadata, cancel: cancel}}).Apply(ctx, p.Request{RootDir: root, Client: "codex", Tier: "deep", MetadataPath: metadata, Operations: []p.Operation{{Kind: "markdown-block", TargetPath: "AGENTS.md", Content: v.NewString("owned instructions")}}})
	if !errors.Is(err, syscall.EIO) || !bytes.Equal(mustRead(t, file), original) {
		t.Fatalf("cancellation lost original bytes/cause: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatal("compensation leaked target metadata/backups", entries, err)
	}
}

func TestProjectionAbsoluteTargetUsesDeclaredVolume(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "route.md")
	root := filepath.Join(directory, "unused-root")
	if filepath.VolumeName(directory) != "" {
		other := "E:"
		if strings.EqualFold(filepath.VolumeName(directory), other) {
			other = "C:"
		}
		root = other + string(filepath.Separator) + "aios-unwritten-projection-root-" + filepath.Base(directory)
	}
	text := "<!-- AIOS ROUTE COMMAND BEGIN -->\nowned route\n<!-- AIOS ROUTE COMMAND END -->\n"
	owner := p.Service{Files: filesystem.ProjectionStore{}}
	request := p.Request{RootDir: root, Client: "opencode", Tier: "compatibility", MetadataPath: filepath.Join(directory, "meta.json"), Operations: []p.Operation{{Kind: "canonical-route-file", TargetPath: file, Content: v.NewString(text)}}}
	if _, err := owner.Apply(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if string(mustRead(t, file)) != text {
		t.Fatal("absolute target was rebased onto source volume")
	}
	request.Mode = "uninstall"
	if _, err := owner.Apply(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("managed absolute route remained", err)
	}
}

func (store *metadataFaultStore) Write(ctx context.Context, file string, raw []byte) error {
	if file == store.metadata && !store.failed {
		store.failed = true
		var err error
		store.forward, err = os.ReadFile(store.target)
		if err != nil {
			return err
		}
		return errors.New("fixture metadata failure")
	}
	return store.ProjectionStore.Write(ctx, file, raw)
}
func TestOriginalProjectionCompensation6(t *testing.T) {
	var corpus struct {
		Rows []struct {
			ID, BeforeBase64, ForwardBase64, FinalBase64 string
			MetadataAbsent                               bool
			Error                                        struct{ Name, Message string }
		}
	}
	if err := json.Unmarshal(mustRead(t, "testdata/original-projections.json"), &corpus); err != nil {
		t.Fatal(err)
	}
	for _, row := range corpus.Rows {
		t.Run(row.ID, func(t *testing.T) {
			var frozenRow struct {
				Arrange struct {
					Operation struct {
						Kind     string
						Fragment *v.Value
					}
					Files []struct {
						Path  string
						State struct{ Base64 string }
					}
				}
				Expect struct {
					Failure, TargetRestoredBytes      string
					MetadataAbsent, BackupPrivateOnly bool
				}
			}
			decodeFrozen(t, row.ID, &frozenRow)
			root := t.TempDir()
			target := filepath.Join(root, "target")
			before, err := base64.StdEncoding.DecodeString(row.BeforeBase64)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(target, before, 0600); err != nil {
				t.Fatal(err)
			}
			store := &metadataFaultStore{metadata: filepath.Join(root, "meta.json"), target: target}
			owner := p.Service{Files: store}
			_, err = owner.Apply(context.Background(), p.Request{RootDir: root, Client: "codex", Tier: "L1", Mode: "sync", MetadataPath: store.metadata, Operations: []p.Operation{{Kind: frozenRow.Arrange.Operation.Kind, TargetPath: "target", Content: frozenRow.Arrange.Operation.Fragment}}, ManagedTargets: []string{"target"}})
			if err == nil || err.Error() != frozenRow.Expect.Failure || err.Error() != row.Error.Message {
				t.Fatalf("Original/frozen error lost: %v", err)
			}
			forward, err := base64.StdEncoding.DecodeString(row.ForwardBase64)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(store.forward, forward) {
				t.Fatalf("Original forward mismatch: want %q; got %q", forward, store.forward)
			}
			final := mustRead(t, target)
			if string(final) != frozenRow.Expect.TargetRestoredBytes || base64.StdEncoding.EncodeToString(final) != row.FinalBase64 {
				t.Fatalf("Frozen compensation mismatch: %q", final)
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "target" {
				t.Fatalf("Metadata or private backup leaked: %v", entries)
			}
		})
	}
}
func decodeFrozen(t *testing.T, id string, target any) {
	t.Helper()
	var corpus struct{ Cases []json.RawMessage }
	if err := json.Unmarshal(mustRead(t, "testdata/frozen-cases.json"), &corpus); err != nil {
		t.Fatal(err)
	}
	for _, row := range corpus.Cases {
		var identity struct{ ID string }
		if err := json.Unmarshal(row, &identity); err != nil {
			t.Fatal(err)
		}
		if identity.ID == id {
			if err := json.Unmarshal(row, target); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("Missing frozen %s", id)
}
