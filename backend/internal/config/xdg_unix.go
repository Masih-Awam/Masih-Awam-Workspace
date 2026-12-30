//go:build !windows

package config

import "github.com/adrg/xdg"

func defaultXDGHomes() (data, state, config string) {
	return xdg.DataHome, xdg.StateHome, xdg.ConfigHome
}
