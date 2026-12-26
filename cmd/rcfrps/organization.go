// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/RulerCor/RCFRP/internal/cluster"
	"github.com/RulerCor/RCFRP/internal/update"
	"github.com/spf13/cobra"
)

func init() {
	org := &cobra.Command{Use: "organization", Short: "Operate a self-hosted GitHub OAuth network"}
	var q cluster.Setup
	var output, issuerPath string
	pack := &cobra.Command{Use: "bundle", Args: cobra.NoArgs, Short: "Create an organization invitation and separate server configurations", RunE: func(cmd *cobra.Command, args []string) error {
		if issuerPath != "" {
			raw, err := update.Read(issuerPath, 256<<10)
			if err != nil {
				return err
			}
			var issuer cluster.Network
			if err := cluster.Decode(raw, &issuer); err != nil {
				return fmt.Errorf("read identity issuer: %w", err)
			}
			q.Issuer = &issuer
		}
		b, err := cluster.Bundle(q)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(output)
			return err
		}
		fmt.Println("Private deployment archive created. Share only organization.rcorg.")
		return nil
	}}
	f := pack.Flags()
	f.StringVar(&q.Name, "name", "RCFRP", "network name")
	f.StringVar(&q.Hosts, "nodes", "", "comma-separated relay IPv4 addresses, primary first")
	f.IntVar(&q.Control, "control", 18443, "TLS control port")
	f.StringVar(&q.Pool, "pool", "20000-20099", "available public TCP and UDP port ranges")
	f.Int64Var(&q.OwnerID, "owner", 0, "numeric GitHub owner ID")
	f.StringVar(&q.ClientID, "client-id", "", "public GitHub OAuth client ID with device flow enabled")
	f.StringVar(&issuerPath, "issuer", "", "trusted GitHub identity service's public .rcorg file")
	pack.MarkFlagsMutuallyExclusive("client-id", "issuer")
	f.StringVar(&output, "output", "organization.zip", "new private ZIP file")
	load := func() (cluster.Config, error) {
		var cfg cluster.Config
		if cfgFile == "" {
			return cfg, errors.New("specify -c node.json")
		}
		var b []byte
		var err error
		if cfgFile == "-" {
			b, err = io.ReadAll(io.LimitReader(os.Stdin, (512<<10)+1))
			if len(b) > 512<<10 {
				return cfg, errors.New("configuration too large")
			}
		} else {
			b, err = update.Read(cfgFile, 512<<10)
		}
		if err != nil {
			return cfg, err
		}
		if err = cluster.Decode(b, &cfg); err != nil {
			return cfg, err
		}
		return cfg, cfg.Validate()
	}
	verify := &cobra.Command{Use: "verify", Args: cobra.NoArgs, Short: "Validate the node identity and service pool offline", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, e := load()
		if e != nil {
			return e
		}
		port, e := cfg.VerifyOptions()
		if e != nil {
			return e
		}
		fmt.Printf("OK, organization node %d of %d\n", cfg.Index+1, len(cfg.Network.Nodes))
		if port != 0 {
			fmt.Printf("Owner Java reservation configured for TCP %d\n", port)
		}
		return nil
	}}
	serve := &cobra.Command{Use: "serve", Args: cobra.NoArgs, Short: "Serve an organization control or relay node under RCU", RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireRCU(); err != nil {
			return err
		}
		cfg, e := load()
		if e != nil {
			return e
		}
		n := cfg.Network.Nodes[cfg.Index]
		ln, e := net.Listen("tcp4", net.JoinHostPort(n.ListenHost(), strconv.Itoa(n.Port)))
		if e != nil {
			return e
		}
		defer ln.Close()
		s, e := cluster.NewServer(cfg, ".")
		if e != nil {
			return e
		}
		finish, e := observeOrg(n.Port, s)
		if e != nil {
			return e
		}
		defer finish()
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return s.Run(ctx, ln)
	}}
	org.AddCommand(pack, verify, serve)
	rootCmd.AddCommand(org)
}
