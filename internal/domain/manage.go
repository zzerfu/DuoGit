package domain

// RepoReadme represents a decoded repository README file from GitHub or Gitee.
type RepoReadme struct {
	Platform Platform `json:"platform"`
	Owner    string   `json:"owner"`
	Repo     string   `json:"repo"`
	Path     string   `json:"path"`
	SHA      string   `json:"sha"`
	Content  string   `json:"content"`
	Exists   bool     `json:"exists"`
}

// UpdateRepoInfoRequest updates a repository's name, path, About metadata, or visibility.
type UpdateRepoInfoRequest struct {
	Name        string `json:"name"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description"`
	Homepage    string `json:"homepage"`
	Private     bool   `json:"private"`
}

// UpdateReadmeRequest creates or updates a repository README file.
type UpdateReadmeRequest struct {
	Path    string `json:"path"`
	SHA     string `json:"sha"`
	Content string `json:"content"`
	Message string `json:"message"`
	Branch  string `json:"branch,omitempty"`
}

// UpdateReleaseRequest edits an existing release's title, notes, tag, or prerelease state.
type UpdateReleaseRequest struct {
	TagName    string `json:"tagName"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	Prerelease bool   `json:"prerelease"`
}

// BilateralReleases holds the full release lists for both platforms in the repository inspector.
type BilateralReleases struct {
	GitHub []Release `json:"github"`
	Gitee  []Release `json:"gitee"`
}
