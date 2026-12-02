package main

type Facts struct {
	Schema      int          `json:"schema"`
	Tool        string       `json:"tool"`
	GeneratedAt string       `json:"generated_at"`
	Root        string       `json:"root"`
	Git         GitInfo      `json:"git"`
	Stats       Stats        `json:"stats"`
	Files       []FileFact   `json:"files"`
	Modules     []Module     `json:"modules"`
	Symbols     []Symbol     `json:"symbols"`
	Routes      []Route      `json:"routes"`
	Config      []ConfigItem `json:"config"`
	Tables      []Table      `json:"tables"`
	Deps        []DepGroup   `json:"deps"`
	Entrypoints []Entrypoint `json:"entrypoints"`

	Capabilities []Capability `json:"capabilities"`

	Vocabulary []DomainTerm `json:"vocabulary"`
	Skipped    []string     `json:"skipped_manifests"`
}

type GitInfo struct {
	Available     bool   `json:"available"`
	Head          string `json:"head"`
	Branch        string `json:"branch"`
	Commits       int    `json:"commits_scanned"`
	FirstCommitAt string `json:"first_commit_at"`
	LastCommitAt  string `json:"last_commit_at"`
	WorkingDirty  bool   `json:"working_tree_dirty"`
}

type Stats struct {
	Files      int        `json:"files"`
	Lines      int        `json:"lines"`
	ByLanguage []LangStat `json:"by_language"`
}

type LangStat struct {
	Language string `json:"language"`
	Files    int    `json:"files"`
	Lines    int    `json:"lines"`
	Code     int    `json:"code_lines"`
}

type FileFact struct {
	Path       string `json:"path"`
	Language   string `json:"language"`
	Lines      int    `json:"lines"`
	CodeLines  int    `json:"code_lines"`
	Bytes      int64  `json:"bytes"`
	SHA        string `json:"sha"`
	Churn      int    `json:"churn"`
	LastCommit string `json:"last_commit_at"`
	Module     string `json:"module"`
}

type Module struct {
	Name      string   `json:"name"`
	Files     int      `json:"files"`
	Lines     int      `json:"lines"`
	Languages []string `json:"languages"`
	Imports   []string `json:"external_imports"`
	DependsOn []string `json:"depends_on_modules"`
}

type Symbol struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Receiver string `json:"receiver,omitempty"`
	Line     int    `json:"line"`
	End      int    `json:"end"`
	Exported bool   `json:"exported"`
	Doc      string `json:"doc,omitempty"`
	Module   string `json:"module"`

	Signature string   `json:"signature,omitempty"`
	Params    []Param  `json:"params,omitempty"`
	Returns   []string `json:"returns,omitempty"`
	Fields    []string `json:"fields,omitempty"`
	Extends   []string `json:"extends,omitempty"`
	Calls     []string `json:"calls,omitempty"`
}

type Param struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type Route struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Framework string `json:"framework"`
	Handler   string `json:"handler,omitempty"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Module    string `json:"module"`
}

type ConfigItem struct {
	Name     string `json:"name"`
	Source   string `json:"source"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Default  string `json:"default,omitempty"`
	Required bool   `json:"required_hint"`
	Module   string `json:"module"`
}

type Table struct {
	Name    string   `json:"name"`
	Source  string   `json:"source"`
	File    string   `json:"file"`
	Line    int      `json:"line"`
	Columns []string `json:"columns"`
	Module  string   `json:"module"`
}

type DepGroup struct {
	Ecosystem string `json:"ecosystem"`
	Manifest  string `json:"manifest"`
	Module    string `json:"module"`
	Deps      []Dep  `json:"deps"`
}

type Dep struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Scope   string `json:"scope,omitempty"`
}

type Entrypoint struct {
	File   string `json:"file"`
	Symbol string `json:"symbol"`
	Kind   string `json:"kind"`
	Module string `json:"module"`
	Line   int    `json:"line"`
}
