package main

import "freeduino-ide/internal/toolchain"

// SetupStatus describes the state of the arduino-cli toolchain.
type SetupStatus struct {
	Ready        bool   `json:"ready"`
	BinaryPath   string `json:"binaryPath"`
	BaseDir      string `json:"baseDir"`
	WorkspaceDir string `json:"workspaceDir"`
	Platform     string `json:"platform"`
	Version      string `json:"version,omitempty"`
}

// SketchFile is a single file belonging to a sketch or the workspace tree.
type SketchFile struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Ext   string `json:"ext"`
	IsDir bool   `json:"isDir"`
}

// Sketch represents an Arduino sketch folder.
type Sketch struct {
	Name  string       `json:"name"`
	Path  string       `json:"path"`
	Files []SketchFile `json:"files"`
}

// BuildRequest parameters for compile/upload operations.
type BuildRequest struct {
	Sketch     string `json:"sketch"`
	FQBN       string `json:"fqbn"`
	Port       string `json:"port,omitempty"`
	Programmer string `json:"programmer,omitempty"`
	Verbose    bool   `json:"verbose"`
}

// BuildResult is the outcome of a build or toolchain command.
type BuildResult struct {
	Success bool   `json:"success"`
	Output  string `json:"output"`
}

// BuildEvent is emitted as streaming output during builds.
type BuildEvent struct {
	Stream string `json:"stream"`
	Text   string `json:"text"`
}

// SerialState describes the serial monitor state.
type SerialState struct {
	Open bool   `json:"open"`
	Port string `json:"port,omitempty"`
	Baud int    `json:"baud,omitempty"`
}

// DevicesEvent is emitted when the set of connected USB/serial devices changes.
// PortsValid reports whether Ports could be fetched from arduino-cli; when it is
// false the frontend should keep its previous board-port list and only update
// SerialPorts.
type DevicesEvent struct {
	Ports       []toolchain.Port `json:"ports"`
	SerialPorts []string         `json:"serialPorts"`
	PortsValid  bool             `json:"portsValid"`
}

// DebugInfo describes debugger availability.
type DebugInfo struct {
	Supported bool     `json:"supported"`
	Message   string   `json:"message"`
	Boards    []string `json:"boards"`
}
