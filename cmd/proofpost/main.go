package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/primodevstudio/proofpost/internal/media"
	"github.com/primodevstudio/proofpost/internal/server"
	"github.com/primodevstudio/proofpost/internal/store"
	"github.com/primodevstudio/proofpost/web"
	"github.com/primodevstudio/proofpost/widget"
)

var version = "dev"

const usage = `ProofPost collects testimonials from your customers and shows them on your site.

Usage:
  proofpost serve                 start the server
  proofpost user add              create a dashboard account
  proofpost user password         reset an account's password
  proofpost demo                  load demo data into a fresh install
  proofpost version

Settings come from the environment:
  PROOFPOST_ADDR          listen address (default :8080)
  PROOFPOST_DATA          folder for the database and videos (default ./data)
  PROOFPOST_PUBLIC_URL    public base URL, e.g. https://reviews.example.com
  PROOFPOST_TRUST_PROXY   set to 1 behind a reverse proxy
  PROOFPOST_MAX_VIDEO_MB  largest video upload in MB (default 100)
  PROOFPOST_DEMO          set to 1 for a public demo: wipes the data folder and loads
                          demo data on start, turns off video uploads, restarts at 03:00 UTC
  PORT                    used as the port when PROOFPOST_ADDR is not set
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "user":
		err = user(os.Args[2:])
	case "demo":
		err = demo()
	case "version", "--version", "-v":
		fmt.Println("proofpost", version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func dataDir() string { return env("PROOFPOST_DATA", "data") }

func openStore() (*store.Store, error) {
	dir := dataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return store.Open(filepath.Join(dir, "proofpost.db"))
}

// secret returns a random value kept in the data folder, used to salt
// hashed IP addresses.
func secret() (string, error) {
	path := filepath.Join(dataDir(), "secret")
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		return strings.TrimSpace(string(b)), nil
	}
	b := make([]byte, 32)
	rand.Read(b)
	s := hex.EncodeToString(b)
	return s, os.WriteFile(path, []byte(s), 0o600)
}

func serve() error {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	demoMode := os.Getenv("PROOFPOST_DEMO") == "1" || os.Getenv("PROOFPOST_DEMO") == "true"
	if demoMode {
		if err := resetDemo(); err != nil {
			return fmt.Errorf("demo reset: %w", err)
		}
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	lib, err := media.New(filepath.Join(dataDir(), "media"), log)
	if err != nil {
		return err
	}
	if lib.FFmpeg == "" {
		log.Warn("ffmpeg not found; videos are kept in the format they were recorded in")
	}
	sec, err := secret()
	if err != nil {
		return err
	}

	srv := server.New(st, lib)
	srv.Log = log
	srv.Secret = sec
	srv.PublicURL = os.Getenv("PROOFPOST_PUBLIC_URL")
	srv.TrustProxy = os.Getenv("PROOFPOST_TRUST_PROXY") == "1"
	srv.EmbedScript = widget.Script
	srv.Demo = demoMode
	if mb, err := strconv.ParseInt(os.Getenv("PROOFPOST_MAX_VIDEO_MB"), 10, 64); err == nil && mb > 0 {
		srv.MaxVideoMB = mb
	}
	if dist, err := fs.Sub(web.Dist, "dist"); err == nil {
		srv.Dashboard = dist
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go srv.Work(ctx)
	if demoMode {
		// Exit at the nightly reset time; the host restarts the process,
		// which reloads the demo data.
		go func() {
			wait := time.Until(nextReset(time.Now().UTC()))
			select {
			case <-time.After(wait):
				log.Info("nightly demo reset: restarting")
				stop()
			case <-ctx.Done():
			}
		}()
	}

	addr := env("PROOFPOST_ADDR", ":"+env("PORT", "8080"))
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		httpSrv.Shutdown(shutdown)
	}()

	if n, _ := st.UserCount(ctx); n == 0 {
		log.Info("no accounts yet; open the dashboard to set one up", "addr", addr)
	} else {
		log.Info("listening", "addr", addr, "version", version)
	}
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func user(args []string) error {
	if len(args) == 0 || (args[0] != "add" && args[0] != "password") {
		return errors.New("use `proofpost user add` or `proofpost user password`")
	}
	fl := flag.NewFlagSet("user", flag.ExitOnError)
	email := fl.String("email", "", "email address")
	name := fl.String("name", "", "display name")
	fl.Parse(args[1:])

	in := bufio.NewReader(os.Stdin)
	ask := func(label string, v *string) {
		for strings.TrimSpace(*v) == "" {
			fmt.Print(label + ": ")
			line, _ := in.ReadString('\n')
			*v = strings.TrimSpace(line)
		}
	}
	ask("Email", email)
	if args[0] == "add" {
		ask("Name", name)
	}
	password, err := readPassword(in)
	if err != nil {
		return err
	}

	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	if args[0] == "password" {
		if err := st.SetPassword(ctx, *email, password); err != nil {
			return err
		}
		fmt.Println("Password updated.")
		return nil
	}
	if _, err := st.CreateUser(ctx, *email, *name, password); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return fmt.Errorf("%s already has an account", *email)
		}
		return err
	}
	fmt.Println("Account created for", *email)
	return nil
}

func readPassword(in *bufio.Reader) (string, error) {
	if p := os.Getenv("PROOFPOST_PASSWORD"); p != "" {
		return p, nil
	}
	fmt.Print("Password (10 characters or more): ")
	var p string
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return "", err
		}
		p = string(b)
	} else {
		line, _ := in.ReadString('\n')
		p = strings.TrimSpace(line)
	}
	if len(p) < 10 {
		return "", errors.New("the password needs at least 10 characters")
	}
	return p, nil
}
