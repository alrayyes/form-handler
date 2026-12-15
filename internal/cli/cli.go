// SPDX-License-Identifier: GPL-3.0-or-later

// Package cli is the form-handler command: argument parsing, the healthcheck
// probe, and starting the server.
//
// It lives out here rather than in package main so that it can be driven the
// way a person drives it — Run, some arguments, two writers — instead of
// through a seam only a neighbouring test can reach.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/alrayyes/form-handler/internal/config"
	"github.com/alrayyes/form-handler/internal/server"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// ErrHealthcheckBadStatus is returned when the probe reaches the server but
// it answers /healthz with anything other than 200.
var ErrHealthcheckBadStatus = errors.New("healthcheck: unexpected status")

// Run parses args and does what they ask, returning the process exit code.
// main() may not return, so everything worth asserting on lives here.
//
// version is what the build stamped into the binary. It is passed in rather
// than read from here so the ldflags stay pointed at package main, which is
// where goreleaser and ko both expect them.
func Run(version string, args []string, stdout, stderr io.Writer) int {
	cmd := newRootCommand(version, stdout)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	cmd.SetArgs(legacySingleDash(args))

	if err := cmd.Execute(); err != nil {
		// Nothing useful to do if even stderr will not take it.
		_, _ = fmt.Fprintln(stderr, "error:", err)

		return 1
	}

	return 0
}

// legacyFlags are the two the standard library's flag package accepted behind a
// single dash, before this command was parsed by pflag.
var legacyFlags = []string{"-healthcheck", "-version"}

// legacySingleDash rewrites those two into the double-dash form pflag needs.
//
// It is a compatibility shim rather than a nicety. `flag` treats a single dash
// and a double dash alike, so `-healthcheck` is what the README documented and,
// more to the point, what the healthcheck baked into already-deployed compose
// files runs. pflag reads a single dash as a cluster of shorthands instead, so
// without this `-healthcheck` becomes `-h -e -a ...` and dies on the first
// letter it does not know: `error: unknown shorthand flag: 'e' in -ealthcheck`.
//
// That fails closed rather than open — a container whose probe cannot parse its
// own arguments is reported unhealthy, not healthy — but it is still a
// perfectly working deployment brought down by an argument that used to work.
//
// Only these two exact arguments are rewritten. Anything else keeps its
// meaning, so `-nonsense` is still an error rather than being promoted into a
// long flag nobody defined.
func legacySingleDash(args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i, arg := range out {
		if slices.Contains(legacyFlags, arg) {
			out[i] = "-" + arg
		}
	}

	return out
}

func newRootCommand(version string, stdout io.Writer) *cobra.Command {
	var healthcheck bool

	cmd := &cobra.Command{
		Use:   "form-handler",
		Short: "Turn contact form submissions into email",
		Long: "Accepts contact form submissions over HTTP and emails them on.\n\n" +
			"Configured from the environment, or from a forms file when FORMS_FILE\n" +
			"is set. See the README for the variables it reads.",
		Args: cobra.NoArgs,
		// A failure from run() is not a usage error, and printing the whole
		// usage block after "could not reach the mail server" buries it. cli()
		// prints the error itself.
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version,
		// Failures are returned, not logged here. cli() prints whatever comes
		// back as "error: ...", so logging it as well reported everything
		// twice — once as JSON on stdout and once as prose on stderr — and
		// left whoever was reading them wondering whether two things had gone
		// wrong or one thing had been said twice.
		RunE: func(cmd *cobra.Command, _ []string) error {
			if healthcheck {
				return probe(cmd.Flags())
			}

			return run(version, stdout, cmd.Flags())
		},
	}

	// -healthcheck exists because the image is distroless: there is no shell,
	// no wget and no curl for a container healthcheck to run. The binary is the
	// only executable in there, so it has to be able to probe itself.
	cmd.Flags().BoolVar(&healthcheck, "healthcheck", false, "probe the local /healthz and exit")
	// The server and the probe both read the address from these, so they
	// cannot disagree about it.
	config.BindFlags(cmd.Flags())
	// Bare version output, not cobra's "form-handler version X" sentence: it is
	// documented as the way to ask a running container which release its digest
	// is, so something may well be reading it.
	cmd.SetVersionTemplate("{{.Version}}\n")

	return cmd
}

// probe asks the running process whether it is serving. Talks to itself over
// the loopback rather than the configured ADDR, which may be a wildcard bind.
func probe(flags *pflag.FlagSet) error {
	addr, err := config.ListenAddr(flags)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("ADDR %q: %w", addr, err)
	}

	client := &http.Client{Timeout: 3 * time.Second}
	// The host is fixed to loopback and only the port is interpolated, from
	// this service's own ADDR rather than from anything a request carries.
	res, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %d", ErrHealthcheckBadStatus, res.StatusCode)
	}

	return nil
}

func run(version string, stdout io.Writer, flags *pflag.FlagSet) error {
	// Configuration is read before the logger exists, because the logger's own
	// level comes out of it. A failure here is reported by Run() rather than
	// logged, which is the one thing that cannot wait for this ordering.
	cfg, err := config.LoadFlags(flags)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	log := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	svc, err := server.Build(cfg, log)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	srv := &http.Server{
		Addr:    cfg.Addr,
		Handler: svc.Handler(),
		// A public endpoint with no read timeout is a slow-loris waiting to
		// happen: a handful of sockets dribbling headers holds the server open.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errs := make(chan error, 1)
	go func() {
		ids := make([]string, 0, len(cfg.Forms))
		for _, f := range cfg.Forms {
			ids = append(ids, f.ID)
		}
		log.Info("listening", "version", version, "addr", cfg.Addr, "forms", ids)

		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		// The drain comes first: /readyz says 503 for DrainDelay while the
		// listener stays open. The grace after it is long enough to finish a
		// message already being delivered, short enough that a deploy is not
		// held up by one.
		if err := svc.Stop(srv, cfg.DrainDelay, 15*time.Second); err != nil {
			return fmt.Errorf("stop: %w", err)
		}

		return nil
	}
}
