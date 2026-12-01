package nativesource

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

const PlanCommand CommandID = "plan"
const ContextAgentCommand CommandID = "ctx-agent"

func shellArg(value string) string {
	if value == "$PWD" {
		return `"$PWD"`
	}
	if value == "${PWD##*/}" {
		return `"${PWD##*/}"`
	}
	if value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_./:@=-", r)
	}) < 0 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
func (s *Source) command(ctx context.Context, id CommandID, args []string) (string, error) {
	if s.config.Runtime == nil {
		return "", fmt.Errorf("native command capability unavailable: %s", id)
	}
	command, err := s.config.Runtime.Resolve(ctx, id, append([]string{}, args...))
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(command.Executable) {
		return "", fmt.Errorf("native command resolver requires an absolute executable for %s", id)
	}
	name := strings.ToLower(filepath.Base(command.Executable))
	if name == "node" || name == "node.exe" {
		return "", fmt.Errorf("native planner refuses Node runtime bridge for %s", id)
	}
	info, err := os.Stat(command.Executable)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("native command executable is not a regular file")
	}
	parts := []string{shellArg(command.Executable)}
	for _, arg := range command.Args {
		parts = append(parts, shellArg(arg))
	}
	return strings.Join(parts, " "), nil
}
func (s *Source) bindRuntime(ctx context.Context, value *v.Value) (*v.Value, error) {
	if value == nil {
		return nil, nil
	}
	value = value.Clone()
	switch value.Kind {
	case v.String:
		prefix := "node " + s.config.SourceRoot + "/scripts/aios.mjs"
		text := value.CoerceString()
		if !strings.HasPrefix(text, prefix) {
			return value, nil
		}
		args := strings.Fields(strings.TrimSpace(strings.TrimPrefix(text, prefix)))
		if len(args) == 0 {
			return nil, fmt.Errorf("canonical hook is missing command ID")
		}
		if args[0] != "plan" {
			return nil, fmt.Errorf("unresolved canonical hook command ID: %s", args[0])
		}
		command, err := s.command(ctx, PlanCommand, args[1:])
		if err != nil {
			return nil, err
		}
		return v.NewString(command), nil
	case v.Array:
		for i, item := range value.Items {
			next, err := s.bindRuntime(ctx, item)
			if err != nil {
				return nil, err
			}
			value.Items[i] = next
		}
	case v.Object:
		for _, key := range value.Keys() {
			next, err := s.bindRuntime(ctx, value.Get(key))
			if err != nil {
				return nil, err
			}
			value.Set(key, next)
		}
	}
	return value, nil
}
