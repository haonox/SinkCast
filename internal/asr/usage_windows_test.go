package asr_test

import (
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func usage(t *testing.T) (time.Duration, int64) {
	t.Helper()
	var start, end, kernel, user windows.Filetime
	proc := windows.CurrentProcess()
	if err := windows.GetProcessTimes(proc, &start, &end, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	// PROCESS_MEMORY_COUNTERS uses pointer-sized byte counts.
	var counters struct {
		Size, PageFaults   uint32
		PeakWorkingSetSize uintptr
		Other              [7]uintptr
	}
	counters.Size = uint32(unsafe.Sizeof(counters))
	read := windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")
	if ok, _, err := read.Call(uintptr(proc), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size)); ok == 0 {
		t.Fatal(err)
	}
	ticks := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	return time.Duration(ticks(kernel)+ticks(user)) * 100 * time.Nanosecond, int64(counters.PeakWorkingSetSize / 1024)
}
