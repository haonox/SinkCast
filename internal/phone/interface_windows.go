package phone

import (
	"net"

	"golang.org/x/sys/windows"
)

// Adapter names are localized and can be renamed. Use the interface type
// and HardwareInterface bit to exclude virtual switches and VPN adapters.
func interfaceKind(iface net.Interface) networkKind {
	row := windows.MibIfRow2{InterfaceIndex: uint32(iface.Index)}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row) != nil {
		return ignored
	}
	return adapterKind(row.Type, row.InterfaceAndOperStatusFlags)
}

func adapterKind(typ uint32, flags uint8) networkKind {
	const hardwareInterface = 1
	if flags&hardwareInterface == 0 {
		return ignored
	}
	switch typ {
	case windows.IF_TYPE_IEEE80211:
		return wifi
	case windows.IF_TYPE_ETHERNET_CSMACD:
		return wired
	}
	return ignored
}
