// Package appserver consolidates shared Workspace server lifecycle, admin password reset,
// and local healthcheck logic used by both cmd/mawam and cmd/server.
package appserver

import (
	"net"
	"net/http"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

// HealthcheckURL builds the local /healthz URL from effective port and bind-host settings.
func HealthcheckURL(portFlag, bindFlag string) string {
	port := config.ResolveEffectivePort(portFlag)
	bindHost := config.ResolveEffectiveBindHost(bindFlag)
	host := config.ResolveHealthcheckHost(bindHost)
	return "http://" + net.JoinHostPort(host, port) + "/healthz"
}

// Healthcheck probes /healthz on the resolved local address and returns 0 when healthy, 1 otherwise.
func Healthcheck(portFlag, bindFlag string) int {
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(HealthcheckURL(portFlag, bindFlag))
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
