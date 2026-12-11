package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"work-tailnet/internal/gateway"
)

func run() error {
	home, _ := os.UserHomeDir()
	defaultConfig := os.Getenv("WORK_TAILNET_CONFIG")
	if defaultConfig == "" {
		defaultConfig = filepath.Join(home, ".config/work-tailnet/config.json")
	}
	config := flag.String("config", defaultConfig, "private work-tailnet JSON config")
	listen := flag.String("listen", "127.0.0.1:54239", "IPv4 loopback listen address")
	upstream := flag.String("upstream", "127.0.0.1:1056", "work Tailscale HTTP proxy")
	check := flag.Bool("check", false, "validate configuration and exit")
	list := flag.Bool("list", false, "list local MCP URLs (never upstream credentials)")
	flag.Parse()
	routes, err := gateway.Load(*config)
	if err != nil {
		return err
	}
	if *check {
		fmt.Println("MCP route configuration is valid.")
		return nil
	}
	if *list {
		names := make([]string, 0, len(routes))
		for name := range routes {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Printf("%s\thttp://%s%s%s\n", name, *listen, gateway.Prefix, name)
		}
		return nil
	}
	for _, address := range []string{*listen, *upstream} {
		host, _, err := net.SplitHostPort(address)
		if err != nil || host != "127.0.0.1" {
			return fmt.Errorf("listen and upstream must use 127.0.0.1")
		}
	}
	listener, err := net.Listen("tcp4", *listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	if listener.Addr().String() == *upstream {
		return fmt.Errorf("upstream must differ from listener")
	}
	h := gateway.New(*config, *upstream, listener.Addr().String())
	defer h.Close()
	server := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 64 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	fmt.Fprintln(os.Stderr, "Work-tailnet MCP gateway listening on", listener.Addr())
	err = server.Serve(listener)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tswork-mcp:", err)
		os.Exit(1)
	}
}
