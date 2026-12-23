package update

type Result struct {
	CurrentVersion  string        `json:"currentVersion"`
	LatestVersion   string        `json:"latestVersion,omitempty"`
	RestoredVersion string        `json:"restoredVersion,omitempty"`
	UpdateAvailable bool          `json:"updateAvailable"`
	Updated         bool          `json:"updated"`
	RolledBack      bool          `json:"rolledBack,omitempty"`
	RestartRequired bool          `json:"restartRequired,omitempty"`
	ReleaseURL      string        `json:"releaseUrl,omitempty"`
	InstallMethod   InstallMethod `json:"installMethod"`
	UpdateCommand   string        `json:"updateCommand,omitempty"`
	DevBuild        bool          `json:"devBuild,omitempty"`
	Max             string        `json:"max,omitempty"`
}
