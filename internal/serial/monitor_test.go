package serial

import (
	"errors"
	"testing"
	"time"

	"go.bug.st/serial"
)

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

type failingPort struct {
	closed bool
}

func (f *failingPort) SetMode(*serial.Mode) error  { return nil }
func (f *failingPort) Read([]byte) (int, error)    { return 0, errors.New("port gone") }
func (f *failingPort) Write(p []byte) (int, error) { return len(p), nil }
func (f *failingPort) Drain() error                { return nil }
func (f *failingPort) ResetInputBuffer() error     { return nil }
func (f *failingPort) ResetOutputBuffer() error    { return nil }
func (f *failingPort) SetDTR(bool) error           { return nil }
func (f *failingPort) SetRTS(bool) error           { return nil }
func (f *failingPort) GetModemStatusBits() (*serial.ModemStatusBits, error) {
	return &serial.ModemStatusBits{}, nil
}
func (f *failingPort) SetReadTimeout(time.Duration) error { return nil }
func (f *failingPort) Close() error {
	f.closed = true
	return nil
}
func (f *failingPort) Break(time.Duration) error { return nil }

func TestReadErrorResetsMonitor(t *testing.T) {
	m := NewMonitor()
	p := &failingPort{}
	stop := make(chan struct{})
	m.mu.Lock()
	m.port = p
	m.stopCh = stop
	m.mu.Unlock()

	dropped := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		m.readLoop(p, stop, func(string) {}, func() { dropped <- struct{}{} })
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("readLoop did not exit after a read error")
	}
	if m.IsOpen() {
		t.Fatal("monitor should report closed after a read error")
	}
	select {
	case <-dropped:
	default:
		t.Fatal("onDrop was not invoked on a read error")
	}
	if !p.closed {
		t.Fatal("failed port should be closed")
	}
	if err := m.Close(); err != nil {
		t.Fatalf("Close after drop: %v", err)
	}
}

func TestStaleReadLoopDoesNotResetNewSession(t *testing.T) {
	m := NewMonitor()
	oldStop := make(chan struct{})
	newStop := make(chan struct{})
	oldPort := &failingPort{}
	newPort := &failingPort{}
	m.mu.Lock()
	m.port = newPort
	m.stopCh = newStop
	m.mu.Unlock()

	if m.resetIfCurrent(oldPort, oldStop) {
		t.Fatal("stale read loop must not reset a newer session")
	}
	if !m.IsOpen() {
		t.Fatal("new session should remain open")
	}
	if oldPort.closed {
		t.Fatal("stale port should not be closed by resetIfCurrent")
	}
}
