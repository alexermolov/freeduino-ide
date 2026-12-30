// C++ and Arduino identifiers offered as fallback completions when the symbol
// index has no matching declarations.

export const CPP_KEYWORDS = [
  'void', 'int', 'unsigned', 'signed', 'long', 'short', 'char', 'bool', 'float', 'double',
  'const', 'static', 'volatile', 'struct', 'class', 'enum', 'typedef', 'namespace', 'template',
  'public', 'private', 'protected', 'virtual', 'inline', 'extern', 'return', 'if', 'else',
  'for', 'while', 'do', 'switch', 'case', 'break', 'continue', 'default', 'true', 'false',
  'nullptr', 'sizeof', 'new', 'delete', 'this', 'using', 'auto',
  'uint8_t', 'uint16_t', 'uint32_t', 'int8_t', 'int16_t', 'int32_t', 'size_t', 'String', 'byte', 'boolean',
]

export const ARDUINO_CONSTS = [
  'HIGH', 'LOW', 'INPUT', 'OUTPUT', 'INPUT_PULLUP', 'LED_BUILTIN',
  'A0', 'A1', 'A2', 'A3', 'A4', 'A5', 'A6', 'A7',
  'pinMode', 'digitalWrite', 'digitalRead', 'analogRead', 'analogWrite',
  'delay', 'delayMicroseconds', 'millis', 'micros', 'map', 'constrain', 'min', 'max',
  'Serial', 'Serial1', 'Serial2', 'Serial3', 'Wire', 'SPI', 'EEPROM',
  'setup', 'loop',
]
