// Package cmd implements the eyas command line interface.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/joernott/eyas/server"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// Version is set at build time with
// -ldflags "-X github.com/joernott/eyas/cmd.Version=x.y.z".
var Version = "dev"

// Static is the embedded frontend, set by main.
var Static fs.FS

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "eyas",
	Short: "EYAml Server is a web frontend for encrypting passwords for puppet/hiera",
	Long: `A web frontend for hiera-eyaml compatible PKCS7 encryption which allows users to
encrypt passwords for hiera without installing eyaml and getting the public keys.
Eyas allows batch encryption of whole YAML and CSV files for one or more keys.`,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		closeLog, err := initLogging(viper.GetString("logfile"), viper.GetString("loglevel"))
		if err != nil {
			return err
		}
		defer func() { _ = closeLog() }()
		srv, err := server.New(server.Config{
			Listen:   net.JoinHostPort(viper.GetString("bind"), strconv.Itoa(viper.GetInt("port"))),
			TLS:      viper.GetBool("ssl"),
			CertFile: viper.GetString("sslcert"),
			KeyFile:  viper.GetString("sslkey"),
			KeyDir:   viper.GetString("keydir"),
			Version:  Version,
		}, Static)
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return srv.Run(ctx)
	},
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the eyas version",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Fprintln(cmd.OutOrStdout(), Version)
	},
}

// Execute runs the root command.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.AddCommand(versionCmd)

	f := rootCmd.PersistentFlags()
	f.StringVar(&cfgFile, "config", "eyas.yaml", "Config file (optional unless given explicitly)")
	f.BoolP("ssl", "s", true, "Whether to use SSL or not")
	f.StringP("bind", "b", "", "Address to listen on, all interfaces if empty")
	f.IntP("port", "p", 8443, "Port to run the server on")
	f.String("sslcert", "ssl/server.crt", "TLS certificate file (PEM)")
	f.String("sslkey", "ssl/server.key", "TLS private key file (PEM, unencrypted)")
	f.StringP("keydir", "k", "keys", "Folder containing directories with PKCS7 public keys")
	f.StringP("logfile", "l", "", "Where to log, defaults to stderr")
	f.StringP("loglevel", "L", "info", "Loglevel can be one of panic, fatal, error, warn, info, debug, trace")
	for _, name := range []string{"ssl", "bind", "port", "sslcert", "sslkey", "keydir", "logfile", "loglevel"} {
		if err := viper.BindPFlag(name, f.Lookup(name)); err != nil {
			panic(err)
		}
	}
}

func initConfig() {
	viper.SetEnvPrefix("EYAS")
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()
	viper.SetConfigFile(cfgFile)
	viper.SetConfigType("yaml")
	err := viper.ReadInConfig()
	if err == nil {
		return
	}
	// The default config file is optional (containers, packages), an
	// explicitly requested one is not.
	_, notFound := errors.AsType[viper.ConfigFileNotFoundError](err)
	if !rootCmd.PersistentFlags().Changed("config") && (notFound || errors.Is(err, fs.ErrNotExist)) {
		return
	}
	fmt.Fprintf(os.Stderr, "Error reading config file %s: %v\n", cfgFile, err)
	os.Exit(1)
}
