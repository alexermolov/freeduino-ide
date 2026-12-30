package toolchain

// Models exposed to the frontend. Field names are JSON-tagged so they arrive
// in camelCase JavaScript-friendly form.

type Board struct {
	Name string `json:"name"`
	FQBN string `json:"fqbn"`
}

type Port struct {
	Address  string  `json:"address"`
	Label    string  `json:"label"`
	Protocol string  `json:"protocol"`
	Boards   []Board `json:"boards,omitempty"`
}

type Core struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Author           string `json:"author,omitempty"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	LatestVersion    string `json:"latestVersion,omitempty"`
	Installed        bool   `json:"installed"`
}

type Library struct {
	Name             string `json:"name"`
	Version          string `json:"version,omitempty"`
	Author           string `json:"author,omitempty"`
	Sentence         string `json:"sentence,omitempty"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	LatestVersion    string `json:"latestVersion,omitempty"`
	Installed        bool   `json:"installed"`
}

type Programmer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform,omitempty"`
}
