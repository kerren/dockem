package utils

type BuildDockerImageParams struct {
	Builder              string
	CacheFrom            []string
	CacheTo              []string
	Directory            string
	DockerPassword       string
	DockerUsername       string
	DockerfilePath       string
	Exclude              []string
	IgnoreBuildDirectory bool
	IgnoreFile           string
	IgnoreVersion        bool
	ImageName            string
	Latest               bool
	MainVersion          bool
	OutputFile           string
	OutputFormat         string
	Platform             []string
	Registry             string
	RespectDockerignore  bool
	Secret               []string
	StrictRegistry       bool
	Tag                  []string
	VersionFile          string
	WatchBaseImages      bool
	WatchDirectory       []string
	WatchFile            []string
}
