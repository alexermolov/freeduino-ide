package serial

import "testing"

func TestNewMonitorClosed(t *testing.T) {
	m := NewMonitor()
	if m.IsOpen() {
		t.Fatal("new monitor should not report open")
	}
	if err := m.Write("hello"); err == nil {
		t.Fatal("expected error writing to a closed port")
	}
}

func TestCloseIdempotent(t *testing.T) {
	m := NewMonitor()
	for i := 0; i < 2; i++ {
		if err := m.Close(); err != nil {
			t.Fatalf("Close #%d: %v", i+1, err)
		}
	}
}

func TestOpenInvalidPort(t *testing.T) {
	m := NewMonitor()
	err := m.Open("__freeduino_nonexistent_port__", 9600, func(string) {})
	if err == nil {
		_ = m.Close()
		t.Fatal("expected error opening a nonexistent port")
	}
	if m.IsOpen() {
		t.Fatal("monitor should not be open after a failed Open")
	}
}
