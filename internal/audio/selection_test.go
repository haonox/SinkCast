package audio

import "testing"

func TestOutputSelection(t *testing.T) {
	d := Devices{DefaultSink: "speakers", Outputs: []Sink{
		{Index: 0, Name: "headphones", Monitor: "headphones loopback"},
		{Index: 5, Name: "speakers", Monitor: "speakers loopback"},
		{Index: 7, Name: "disconnected"},
	}}
	for index, want := range map[int]string{-1: "speakers", 0: "headphones", 5: "speakers"} {
		got, err := d.Output(index)
		if err != nil || got.Name != want {
			t.Fatalf("output %d: %v, %v", index, got, err)
		}
	}
	for _, index := range []int{-2, 1, 7} {
		if _, err := d.Output(index); err == nil {
			t.Fatalf("unexpected fallback for %d", index)
		}
	}
	d.DefaultSink = ""
	if _, err := d.Output(0); err != nil {
		t.Fatal(err)
	}
}
