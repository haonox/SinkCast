package phone

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestAdapterKind(t *testing.T) {
	for _, tc := range []struct {
		typ   uint32
		flags uint8
		want  networkKind
	}{
		{windows.IF_TYPE_IEEE80211, 5, wifi},
		{windows.IF_TYPE_ETHERNET_CSMACD, 1, wired},
		{windows.IF_TYPE_ETHERNET_CSMACD, 4, ignored},
		{windows.IF_TYPE_SOFTWARE_LOOPBACK, 1, ignored},
	} {
		if got := adapterKind(tc.typ, tc.flags); got != tc.want {
			t.Errorf("type %d, flags %d: got %v, want %v", tc.typ, tc.flags, got, tc.want)
		}
	}
}
