package toolchain

import (
	"os"
	"path/filepath"
	"testing"
)

const sampleHeader = `#ifndef SAMPLE_H
#define SAMPLE_H
#define LED_PIN 13
#define SERIAL_BAUD 9600
#define MACRO_FN(x) ((x)+1)
#include <stdint.h>
// a line comment
/* block comment */

enum Mode { MODE_OFF, MODE_ON = 2, MODE_BLINK };
enum class Color : uint8_t { RED, GREEN, BLUE };

typedef struct { int a; } Point;
typedef int MyInt;

class Base {
 public:
  virtual void begin(unsigned long baud) = 0;
  int baseField;
 protected:
  void helper();
};

class Device : public Base {
public:
  Device();
  void write(const char* s);
  int read();
  static int count;
private:
  int _pin;
};

extern Device MyDevice;
void freeFunction(int x);
#endif
`

func indexSymbols(syms []CompletionSymbol) map[string]CompletionSymbol {
	m := make(map[string]CompletionSymbol, len(syms))
	for _, s := range syms {
		m[s.Label] = s
	}
	return m
}

func TestParseHeaderCompletions(t *testing.T) {
	b := &completionBuilder{
		members:   map[string][]CompletionSymbol{},
		parents:   map[string][]string{},
		instances: map[string]string{},
	}
	const file = "/libs/sample/sample.h"
	parseHeader(sampleHeader, file, b)
	idx := b.finish()

	syms := indexSymbols(idx.Symbols)

	if _, ok := syms["LED_PIN"]; !ok {
		t.Error("expected constant LED_PIN")
	}
	if s := syms["LED_PIN"]; s.Kind != "constant" {
		t.Errorf("LED_PIN kind = %q, want constant", s.Kind)
	}
	if s := syms["LED_PIN"]; s.File != file || s.Line != 3 {
		t.Errorf("LED_PIN location = %s:%d, want %s:3", s.File, s.Line, file)
	}
	if _, ok := syms["MACRO_FN"]; ok {
		t.Error("function-like macro MACRO_FN should be skipped")
	}
	if _, ok := syms["SAMPLE_H"]; ok {
		t.Error("include guard SAMPLE_H should be skipped")
	}
	if s := syms["Device"]; s.Kind != "class" {
		t.Errorf("Device kind = %q, want class", s.Kind)
	}
	if s := syms["Device"]; s.Line == 0 {
		t.Error("Device should have a line number")
	}
	if s, ok := syms["freeFunction"]; !ok {
		t.Error("expected top-level function freeFunction")
	} else {
		if len(s.Params) != 1 || s.Params[0] != "int x" {
			t.Errorf("freeFunction params = %v, want [int x]", s.Params)
		}
		if s.Line == 0 {
			t.Error("freeFunction should have a line number")
		}
	}
	if s := syms["MODE_OFF"]; s.Kind != "constant" || s.Line != 10 {
		t.Errorf("MODE_OFF = kind %q line %d, want constant line 10", s.Kind, s.Line)
	}
	if s := syms["MyInt"]; s.Kind != "type" {
		t.Errorf("MyInt kind = %q, want type", s.Kind)
	}

	// Members of Device include its own members and inherited ones from Base.
	deviceMembers := indexSymbols(idx.Members["Device"])
	for _, want := range []string{"write", "read", "count", "_pin", "Device", "begin", "baseField", "helper"} {
		if _, ok := deviceMembers[want]; !ok {
			t.Errorf("Device members missing %q", want)
		}
	}
	if m := deviceMembers["read"]; m.Kind != "method" {
		t.Errorf("read kind = %q, want method", m.Kind)
	}
	if m := deviceMembers["write"]; len(m.Params) != 1 || m.Params[0] != "const char* s" {
		t.Errorf("write params = %v, want [const char* s]", m.Params)
	}
	if m := deviceMembers["begin"]; len(m.Params) != 1 || m.Params[0] != "unsigned long baud" {
		t.Errorf("inherited begin params = %v, want [unsigned long baud]", m.Params)
	}

	// Instance mapping for `MyDevice.` completion.
	if idx.Instances["MyDevice"] != "Device" {
		t.Errorf("Instances[MyDevice] = %q, want Device", idx.Instances["MyDevice"])
	}
}

func TestCompletionIndexHeaders(t *testing.T) {
	base := t.TempDir()
	userDir := filepath.Join(base, "user")
	dataDir := filepath.Join(base, "data")

	libHeader := filepath.Join(userDir, "libraries", "MyLib", "src", "MyLib.h")
	if err := os.MkdirAll(filepath.Dir(libHeader), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(libHeader, []byte("class Foo {};\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Headers under examples/ must not be offered for include completion.
	exampleHeader := filepath.Join(userDir, "libraries", "MyLib", "examples", "Demo", "Demo.h")
	if err := os.MkdirAll(filepath.Dir(exampleHeader), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exampleHeader, []byte("void demo();\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := &Manager{userDir: userDir, dataDir: dataDir}
	idx := m.buildCompletionIndex()

	found := false
	for _, h := range idx.Headers {
		if h == "MyLib.h" {
			found = true
		}
		if h == "Demo.h" {
			t.Error("example header Demo.h should not be indexed")
		}
	}
	if !found {
		t.Errorf("Headers = %v, want to contain MyLib.h", idx.Headers)
	}
}

const sampleForwardAndOverloads = `#ifndef FWD_H
#define FWD_H
class Widget;
struct Plain;
enum class Mode : uint8_t;
enum class Color : uint8_t { RED, GREEN };
enum Legacy { LEGACY_A, LEGACY_B };
class Widget {
 public:
  void begin();
};
void overloaded(int a);
void overloaded(const char* s);
template <typename T>
T clampValue(T v, T lo, T hi);
int globalVar = compute(1);
#endif
`

func TestForwardDeclsOverloadsAndEnums(t *testing.T) {
	b := &completionBuilder{
		members:   map[string][]CompletionSymbol{},
		parents:   map[string][]string{},
		instances: map[string]string{},
	}
	const file = "/libs/sample/fwd.h"
	parseHeader(sampleForwardAndOverloads, file, b)
	idx := b.finish()

	syms := indexSymbols(idx.Symbols)

	// Forward declarations must not shadow the real definition.
	if s, ok := syms["Widget"]; !ok || s.Kind != "class" {
		t.Errorf("Widget = %+v (present %v), want class from the definition", s, ok)
	} else if s.Line != 8 {
		t.Errorf("Widget line = %d, want 8 (the definition, not the forward decl)", s.Line)
	}
	if _, ok := syms["Plain"]; ok {
		t.Error("forward-declared Plain should not be indexed")
	}
	if _, ok := syms["Mode"]; ok {
		t.Error("forward-declared enum Mode should not be indexed")
	}

	// Scoped enum: enumerators live under the enum type, not globally.
	if _, ok := syms["RED"]; ok {
		t.Error("scoped enumerator RED should not leak into global symbols")
	}
	colorMembers := indexSymbols(idx.Members["Color"])
	for _, want := range []string{"RED", "GREEN"} {
		if _, ok := colorMembers[want]; !ok {
			t.Errorf("Color members missing %q", want)
		}
	}

	// Unscoped enum: enumerators stay global and are also members of the type.
	if _, ok := syms["LEGACY_A"]; !ok {
		t.Error("expected global constant LEGACY_A for unscoped enum")
	}
	legacyMembers := indexSymbols(idx.Members["Legacy"])
	if _, ok := legacyMembers["LEGACY_B"]; !ok {
		t.Error("Legacy members missing LEGACY_B")
	}

	// Overloads share a label but keep distinct parameter lists.
	var overloads []CompletionSymbol
	for _, s := range idx.Symbols {
		if s.Label == "overloaded" {
			overloads = append(overloads, s)
		}
	}
	if len(overloads) != 2 {
		t.Errorf("expected 2 overloads of overloaded, got %d", len(overloads))
	}

	// Template prefix is stripped so the signature is clean.
	if s, ok := syms["clampValue"]; !ok {
		t.Error("expected template function clampValue")
	} else {
		if len(s.Params) != 3 || s.Params[0] != "T v" {
			t.Errorf("clampValue params = %v, want [T v T lo T hi]", s.Params)
		}
		if len(s.Detail) < len("template") || s.Detail[:len("template")] == "template" {
			t.Errorf("clampValue detail still contains template prefix: %q", s.Detail)
		}
	}

	// An initialized variable is a variable, not a bogus function from the call.
	if s, ok := syms["globalVar"]; !ok || s.Kind != "variable" {
		t.Errorf("globalVar = %+v (present %v), want variable", s, ok)
	}
	if _, ok := syms["compute"]; ok {
		t.Error("initializer call compute() should not be indexed as a function")
	}
}
