package auth

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	p "github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/presentation"
)

// ExitError carries status after RunCLI has already emitted its public diagnostic.
// Error is empty so the existing native main ExitCode interface won't print twice.
type ExitError struct{}

func (*ExitError) Error() string { return "" }
func (*ExitError) ExitCode() int { return 1 }

// RunCLI owns exactly the five standalone verbs, output and truthful status.
// It never invokes the compatibility JS frontend, Python or another backend.
func RunCLI(parent context.Context, args []string, config Config, stdout, stderr io.Writer) error {
	config = config.defaults()
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	fail := func(message string) error {
		fmt.Fprintln(stderr, "error: "+message)
		return &ExitError{}
	}
	name := "undefined"
	if len(args) != 0 {
		name, args = args[0], args[1:]
	}
	minimum := map[string]int{"set": 3, "get": 1, "list": 0, "delete": 1, "set-username": 2}
	usage := map[string]string{"set": "<site> <account> <password>", "get": "<site> [account]", "delete": "<site> [account]", "set-username": "<site> <username>"}
	count, known := minimum[name]
	if !known {
		return fail("unknown subcommand: " + name + "\nUsage: aios cred <set|get|list|delete|set-username>")
	}
	if len(args) < count {
		return fail("Usage: aios cred " + name + " " + usage[name])
	}
	if name == "list" {
		entries, err := list(ctx, config.Credentials)
		if err != nil {
			return fail(credentials.Message(err))
		}
		_, err = fmt.Fprintln(stdout, p.List(entries))
		return err
	}
	site := args[0]
	if !credentials.Supported(site) {
		return fail("Unsupported site: " + site + ". Supported: " + strings.Join(credentials.Sites, ", "))
	}
	account := "default"
	if name == "set" || (name == "get" || name == "delete") && len(args) > 1 {
		account = args[1]
	}
	key := credentials.Key{Site: site, Account: account, Kind: credentials.Password}
	var err error
	output := "ok"
	switch name {
	case "set":
		err = config.Credentials.Replace(ctx, key, args[2])
	case "get":
		var value credentials.Value
		value, err = config.Credentials.Read(ctx, key)
		if err == nil && !value.Present {
			return fail("credential not found")
		}
		output = credentials.CLIText(value.Text)
	case "delete":
		_, err = config.Credentials.Delete(ctx, key)
		output = "deleted"
	case "set-username":
		key.Kind = credentials.Username
		err = config.Credentials.Replace(ctx, key, args[1])
	}
	if err != nil {
		return fail(credentials.Message(err))
	}
	_, err = fmt.Fprintln(stdout, output)
	return err
}

func list(ctx context.Context, store credentials.Store) ([]p.Object, error) {
	entries := []p.Object{}
	for _, site := range credentials.Sites {
		key := credentials.Key{Site: site, Account: "default", Kind: credentials.Password}
		has, err := store.Exists(ctx, key)
		if err != nil {
			return nil, err
		}
		key.Kind = credentials.Username
		user, err := store.Read(ctx, key)
		if err != nil {
			return nil, err
		}
		if !has && user.Text == "" {
			continue
		}
		text := user.Text
		if has && text == "" {
			text = "(not set)"
		}
		entries = append(entries, p.Object{{Name: "site", Value: site}, {Name: "account", Value: "default"}, {Name: "username", Value: text}, {Name: "has_password", Value: has}})
	}
	return entries, nil
}
