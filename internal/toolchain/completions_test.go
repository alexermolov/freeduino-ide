package toolchain

import "testing"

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
