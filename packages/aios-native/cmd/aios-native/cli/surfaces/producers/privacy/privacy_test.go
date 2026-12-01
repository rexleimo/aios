package privacy_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/privacy"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestPrivacyInitBytesMatchOriginalSource(t *testing.T) {
	node, root := os.Getenv("LIFECYCLE_ORACLE_NODE"), os.Getenv("LIFECYCLE_SOURCE_ROOT")
	if node == "" || root == "" {
		t.Fatal("explicit original source oracle inputs required")
	}
	for _, input := range []string{"", `{"enabled":false,"mode":"hybrid","user":"keep","ollama":{"enabled":true,"timeoutMs":"3.9","model":" local "}}`, `{"protectPatterns":[" custom ",0,false,null,{}],"mode":"bad","ollama":null,"enforcement":false}`, `{"ollama":{"timeoutMs":true},"enforcement":{"detectSensitiveContent":0}}`} {
		t.Run(input, func(t *testing.T) {
			workspace := t.TempDir()
			actual, expected := filepath.Join(workspace, "actual.json"), filepath.Join(workspace, "expected.json")
			if input != "" {
				for _, file := range []string{actual, expected} {
					if err := os.WriteFile(file, []byte(input), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := (p.Service{Home: workspace, Path: actual}).Install(context.Background(), l.Options{}); err != nil {
				t.Fatal(err)
			}
			oracle, err := filepath.Abs("oracle.mjs")
			if err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			child, err := native.StartOwned(context.Background(), native.Spec{Path: node, Args: []string{oracle, root, expected}, Cwd: workspace, Env: os.Environ()}, nil, &out, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			termination, waitErr := child.Wait()
			closeErr := child.Close()
			if waitErr != nil || closeErr != nil || termination.ChildExit != 0 || !termination.ReadersJoined || !termination.InputJoined || !termination.OwnedTreeGone {
				t.Fatalf("source oracle failed %+v %v %v %s", termination, waitErr, closeErr, stderr.String())
			}
			a, err := os.ReadFile(actual)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(expected)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(a, b) {
				t.Fatalf("source bytes differ\nnative=%s\nsource=%s", a, b)
			}
		})
	}
}
func TestPrivacyMalformedInputAndPreview(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "privacy.json")
	if err := os.WriteFile(file, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	s := p.Service{Home: root, Path: file}
	if err := s.Install(context.Background(), l.Options{DryRun: true}); err != nil {
		t.Fatal(err)
	}
	err := s.Install(context.Background(), l.Options{})
	if err == nil || !strings.Contains(err.Error(), "Invalid JSON in ") {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != "{broken" {
		t.Fatal("invalid config overwritten")
	}
}
