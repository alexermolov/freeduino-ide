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
// onData.
func (m *Monitor) Open(portName string, baud int, onData func(string)) error {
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
	go m.readLoop(p, m.stopCh, onData)
	return nil
}

func (m *Monitor) readLoop(p serial.Port, stop chan struct{}, onData func(string)) {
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
			return
		}
	}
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
