package cmd

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// healthcheckCmd queries /healthz of the locally running server. It exists
// for container health checks, as the distroless image has no shell or curl.
var healthcheckCmd = &cobra.Command{
	Use:   "healthcheck",
	Short: "Check whether the local eyas server is healthy (exit code 0) or not",
	RunE: func(cmd *cobra.Command, args []string) error {
		url := healthURL(viper.GetBool("ssl"), viper.GetString("bind"), viper.GetInt("port"))
		client := &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				// The check only connects to the local server, whose certificate
				// is usually issued for the public host name.
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // local health check
			},
		}
		res, err := client.Get(url)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("%s returned %s", url, res.Status)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(healthcheckCmd)
}

func healthURL(ssl bool, bind string, port int) string {
	scheme := "http"
	if ssl {
		scheme = "https"
	}
	if ip := net.ParseIP(bind); bind == "" || (ip != nil && ip.IsUnspecified()) {
		bind = "127.0.0.1"
	}
	return scheme + "://" + net.JoinHostPort(bind, strconv.Itoa(port)) + "/healthz"
}
