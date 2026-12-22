// Setup configures a freshly scaffolded project by removing the features it
// does not need, adopting the project's module path and application name,
// and then deleting itself.
//
// Without -y, an interactive form asks which features to keep, starting from
// the flag values. With -y, the flags alone decide:
//
//	go run ./cmd/setup
//	go run ./cmd/setup -y -server=false -packages=worker,retry
//	make setup ARGS="-y -postgres-hosting=external"
//
// The flags are:
//
//	-y                 apply without prompting
//	-name              application binary and cmd/ directory name
//	                   (default derived from go.mod when scaffolded)
//	-server            keep the HTTP server (default true)
//	-client            keep the HTTP client (default true)
//	-docker            keep the Docker files (default true)
//	-postgres          keep PostgreSQL support (default true)
//	-postgres-hosting  PostgreSQL hosting: docker or external (default docker)
//	-packages          comma-separated names of optional packages to keep:
//	                   worker, retry, state, cycle, fake, ptr (default all)
//
// At least one of the server or the client must be kept. Giving
// -postgres-hosting is rejected when PostgreSQL is not kept, and docker
// hosting is rejected when Docker is not kept.
//
// Project files mark feature-specific code with comments. A block runs from
// a full-line "# [tag]" or "// [tag]" to the matching "[/tag]", and blocks
// may nest. A trailing comment made only of tags, as in
// `"net/http" // [server]`, marks a single line, which is removed when any of
// its tags is. Markdown has neither comment style, so README.md and
// AGENTS.md write both kinds of marker as an HTML comment, "<!-- [tag] -->",
// which a renderer hides outside code fences. After removing the sections of
// disabled features, setup strips the remaining markers, adopts the project
// identity, and runs go mod tidy and go fmt.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
)

// errUserAborted reports that the user quit the form without answering.
var errUserAborted = errors.New("user aborted")

func main() {
	if err := run(); err != nil {
		if errors.Is(err, errUserAborted) {
			os.Exit(130)
		}

		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

// run collects the configuration from flags or the form and applies it.
func run() error {
	c, yes, err := parseFlags(os.Args[1:])
	if err != nil {
		return err
	}

	if !yes {
		confirmed, err := runForm(&c)
		if err != nil {
			return err
		}

		if !confirmed {
			fmt.Println("setup cancelled")

			return nil
		}
	}

	if err := c.validate(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	return apply(ctx, c)
}

// flagPostgresHosting names the flag that chooses the PostgreSQL hosting.
const flagPostgresHosting = "postgres-hosting"

// parseFlags parses the command line into the initial configuration and
// reports whether -y was given, in which case the configuration is final.
// Invalid flags print usage and exit the process. A hosting flag that
// contradicts the other flags is returned as an error.
func parseFlags(args []string) (c config, yes bool, err error) {
	c.packages = packageNames()

	flags := flag.NewFlagSet("setup", flag.ExitOnError)
	flags.BoolVar(&yes, "y", false, "apply without prompting")
	flags.StringVar(&c.appName, "name", "", "application binary and cmd/ directory `name` (default derived from go.mod)")
	flags.BoolVar(&c.server, "server", true, "keep the HTTP server")
	flags.BoolVar(&c.client, "client", true, "keep the HTTP client")
	flags.BoolVar(&c.docker, "docker", true, "keep the Docker files")
	flags.BoolVar(&c.postgres, "postgres", true, "keep PostgreSQL support")
	flags.TextVar(&c.pgHosting, flagPostgresHosting, hostingDocker, "PostgreSQL `hosting`: docker or external")

	// The backquoted word names the flag's argument in the usage message.
	packagesUsage := fmt.Sprintf("comma-separated `names` of optional packages to keep: %s (default all)", strings.Join(packageNames(), ","))
	flags.Func("packages", packagesUsage, func(list string) error {
		names, err := parsePackages(list)
		if err != nil {
			return err
		}

		c.packages = names

		return nil
	})

	if err := flags.Parse(args); err != nil {
		return config{}, false, err
	}

	if flags.NArg() > 0 {
		return config{}, false, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}

	c.appName = strings.TrimSpace(c.appName)
	if c.appName != "" {
		if err := validateAppName(c.appName); err != nil {
			return config{}, false, err
		}
	}

	if isSet(flags, flagPostgresHosting) {
		if err := checkHosting(c); err != nil {
			return config{}, false, err
		}
	}

	return c, yes, nil
}

// isSet reports whether the flag called name was given on the command line.
func isSet(flags *flag.FlagSet, name string) bool {
	set := false

	flags.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})

	return set
}

// checkHosting rejects an explicitly given hosting that the rest of c would
// silently override: any hosting without PostgreSQL, and docker hosting
// without Docker.
func checkHosting(c config) error {
	if !c.postgres {
		return fmt.Errorf("-%s requires -postgres", flagPostgresHosting)
	}

	if !c.docker && c.pgHosting == hostingDocker {
		return fmt.Errorf("-%s=%s requires -docker", flagPostgresHosting, hostingDocker)
	}

	return nil
}

// parsePackages splits a comma-separated list of optional package names. It
// rejects names missing from optionalPackages. An empty list keeps none.
func parsePackages(list string) ([]string, error) {
	known := packageNames()

	var names []string
	for name := range strings.SplitSeq(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		if !slices.Contains(known, name) {
			return nil, fmt.Errorf("unknown package %q, want any of %s", name, strings.Join(known, ","))
		}

		names = append(names, name)
	}

	return names, nil
}

// apply removes everything c disables, strips the remaining markers, deletes
// the setup command, adopts the project's module path and application name,
// and tidies the module. Malformed markers abort before anything changes. A
// failed file or directory change does not stop the remaining steps but makes
// apply return an error. So does a failed or interrupted go mod tidy or go
// fmt, once the changes themselves succeeded.
func apply(ctx context.Context, c config) error {
	removal := c.removal()

	files, err := loadMarkedFiles(markedFiles)
	if err != nil {
		return err
	}

	// Rewrite before removing paths so that a marked file being deleted,
	// such as compose.yaml, is not recreated.
	changeErr := errors.Join(
		rewriteFiles(files, removal.tags),
		removePaths(removal.paths),
		adoptProjectIdentity(c.appName),
	)

	tidyErr := errors.Join(
		runGo(ctx, "mod", "tidy"),
		runGo(ctx, "fmt", "./..."),
	)

	if changeErr != nil {
		return fmt.Errorf("setup incomplete: %w", changeErr)
	}

	if tidyErr != nil {
		return fmt.Errorf("features removed, but the module was not tidied; run go mod tidy and go fmt ./... by hand: %w", tidyErr)
	}

	fmt.Println("\nsetup complete")

	return nil
}

// runGo runs the go command with args, streaming its output. Canceling ctx
// stops the command.
func runGo(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}

	return nil
}
