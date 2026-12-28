package phone

import (
	"net"
	"strings"
)

func interfaceKind(iface net.Interface) networkKind {
	switch {
	case strings.HasPrefix(iface.Name, "wl"):
		return wifi
	case strings.HasPrefix(iface.Name, "en") || strings.HasPrefix(iface.Name, "eth"):
		return wired
	}
	return ignored
}
