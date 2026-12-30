package toolchain

import "testing"

// Output shape of arduino-cli 1.x: an object keyed by "platforms" where the
// display name is nested inside releases and the author is called "maintainer".
const cli1xCoreSearchOutput = `{
  "platforms": [
    {
      "id": "arduino:avr",
      "maintainer": "Arduino",
      "website": "https://www.arduino.cc/",
      "email": "packages@arduino.cc",
      "indexed": true,
      "releases": {
        "1.8.6": { "name": "Arduino AVR Boards", "version": "1.8.6" },
        "1.8.8": { "name": "Arduino AVR Boards", "version": "1.8.8" }
      },
      "installed_version": "",
      "latest_version": "1.8.8"
    },
    {
      "id": "arduino:samd",
      "maintainer": "Arduino",
      "releases": {
        "1.8.4": { "name": "Arduino SAMD Boards", "version": "1.8.4" }
      },
      "installed_version": "1.8.4",
      "latest_version": "1.8.4"
    }
  ]
}`

func TestParseCoresCLI1x(t *testing.T) {
	cores, err := parseCores(cli1xCoreSearchOutput)
	if err != nil {
		t.Fatalf("parseCores: %v", err)
	}
	if len(cores) != 2 {
		t.Fatalf("got %d cores; want 2", len(cores))
	}
	avr := cores[0]
	if avr.ID != "arduino:avr" || avr.Name != "Arduino AVR Boards" || avr.Author != "Arduino" {
		t.Fatalf("unexpected avr core: %+v", avr)
	}
	if avr.LatestVersion != "1.8.8" || avr.Installed || avr.InstalledVersion != "" {
		t.Fatalf("unexpected avr install state: %+v", avr)
	}
	samd := cores[1]
	if samd.Name != "Arduino SAMD Boards" || !samd.Installed || samd.InstalledVersion != "1.8.4" {
		t.Fatalf("unexpected samd core: %+v", samd)
	}
}

func TestParseCoresLegacyArray(t *testing.T) {
	out := `[{"id":"arduino:avr","name":"Arduino AVR Boards","author":"Arduino","installed_version":"1.8.6","latest_version":"1.8.6"}]`
	cores, err := parseCores(out)
	if err != nil {
		t.Fatalf("parseCores: %v", err)
	}
	if len(cores) != 1 || cores[0].Name != "Arduino AVR Boards" || !cores[0].Installed {
		t.Fatalf("unexpected cores: %+v", cores)
	}
}

func TestParseCoresEmptyArray(t *testing.T) {
	cores, err := parseCores(`[]`)
	if err != nil {
		t.Fatalf("parseCores: %v", err)
	}
	if len(cores) != 0 {
		t.Fatalf("got %d cores; want 0", len(cores))
	}
}

func TestParseCoresEmptyPlatforms(t *testing.T) {
	cores, err := parseCores(`{"platforms":[]}`)
	if err != nil {
		t.Fatalf("parseCores: %v", err)
	}
	if len(cores) != 0 {
		t.Fatalf("got %d cores; want 0", len(cores))
	}
}
