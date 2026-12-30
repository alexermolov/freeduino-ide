package serial

import (
	"errors"
	"sync"
	"time"

	"go.bug.st/serial"
)

// Monitor reads from and writes to an Arduino serial port.
type Monitor struct {
	mu     sync.Mutex
	port   serial.Port
	stopCh chan struct{}
}

// NewMonitor creates a serial monitor.
func NewMonitor() *Monitor {
	return &Monitor{}
}

// ListPorts returns the available serial port names.
func (m *Monitor) ListPorts() ([]string, error) {
	return serial.GetPortsList()
}

// Open opens portName at the given baud rate and streams incoming data to
// onData. An optional onDrop callback is invoked if the port is lost
// unexpectedly (for example when the board is unplugged).
func (m *Monitor) Open(portName string, baud int, onData func(string), onDrop ...func()) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.port != nil {
		return errors.New("serial port is already open")
	}
	if baud <= 0 {
		baud = 9600
	}
	mode := &serial.Mode{
		BaudRate: baud,
	}
	p, err := serial.Open(portName, mode)
	if err != nil {
		return err
	}
	_ = p.SetReadTimeout(200 * time.Millisecond)
	m.port = p
	m.stopCh = make(chan struct{})
	var drop func()
	if len(onDrop) > 0 {
		drop = onDrop[0]
	}
	go m.readLoop(p, m.stopCh, onData, drop)
	return nil
}

func (m *Monitor) readLoop(p serial.Port, stop chan struct{}, onData func(string), onDrop func()) {
	buf := make([]byte, 2048)
	for {
		select {
		case <-stop:
			return
		default:
		}
		n, err := p.Read(buf)
		if n > 0 && onData != nil {
			onData(string(buf[:n]))
		}
		if err != nil {
			// A read error while this session is still active means the port
			// disappeared (cable unplugged, board reset, ...). Reset the monitor
			// state so a new Open is possible and let the caller know.
			if m.resetIfCurrent(p, stop) && onDrop != nil {
				onDrop()
			}
			return
		}
	}
}

// resetIfCurrent clears the port state when stop still identifies the active
// session, returning true if the state was reset by this call.
func (m *Monitor) resetIfCurrent(p serial.Port, stop chan struct{}) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopCh != stop {
		return false
	}
	_ = p.Close()
	m.port = nil
	m.stopCh = nil
	return true
}

// Write sends data to the open port.
func (m *Monitor) Write(data string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.port == nil {
		return errors.New("serial port is not open")
	}
	_, err := m.port.Write([]byte(data))
	return err
}

// Close closes the open port, if any.
func (m *Monitor) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.port == nil {
		return nil
	}
	close(m.stopCh)
	err := m.port.Close()
	m.port = nil
	m.stopCh = nil
	return err
}

// IsOpen reports whether a port is currently open.
func (m *Monitor) IsOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.port != nil
}
