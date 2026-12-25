package configure

// Config represents the main configuration structure.
type Config struct {
	Version  string             `yaml:"version"`
	Language string             `yaml:"language"`
	Verbose  bool               `yaml:"verbose"`
	Exec     ExecConfig         `yaml:"exec"`
	Profile  string             `yaml:"profile"`
	Profiles map[string]Profile `yaml:"profiles"`
	Beep     BeepConfig         `yaml:"beep"`
	Compact  CompactConfig      `yaml:"compact"`
}

// ExecConfig represents exec settings.
type ExecConfig struct {
	Timeout string `yaml:"timeout"`
}

// Profile represents a configuration profile.
type Profile struct {
	LLM LLMConfig `yaml:"llm"`
	Web WebConfig `yaml:"web"`
}

// LLMConfig represents LLM settings.
type LLMConfig struct {
	BaseURL         string  `yaml:"base_url"`
	APIKey          string  `yaml:"api_key"`
	Model           string  `yaml:"model"`
	Context         int     `yaml:"context"`
	Temperature     float64 `yaml:"temperature"`
	TopP            float64 `yaml:"top_p"`
	ReasoningEffort string  `yaml:"reasoning_effort"`
}

// WebConfig represents web proxy settings.
type WebConfig struct {
	Proxy ProxyConfig `yaml:"proxy"`
}

// ProxyConfig represents proxy settings.
type ProxyConfig struct {
	HTTP    string `yaml:"http"`
	HTTPS   string `yaml:"https"`
	Noproxy string `yaml:"noproxy"`
}

// BeepConfig represents beep notification settings.
type BeepConfig struct {
	Enable  bool   `yaml:"enable"`
	Timeout string `yaml:"timeout"`
}

// CompactConfig represents compact settings.
type CompactConfig struct {
	Mode      string `yaml:"mode"`
	Threshold int    `yaml:"threshold"`
	SaveTail  int    `yaml:"save_tail"`
}

// RagConfig represents the RAG plugin configuration.
type RagConfig struct {
	Enable  bool          `yaml:"enable"`
	Store   StoreConfig   `yaml:"store"`
	Chunk   ChunkConfig   `yaml:"chunk"`
	Search  SearchConfig  `yaml:"search"`
	Qdrant  QdrantConfig  `yaml:"qdrant"`
	Chromem ChromemConfig `yaml:"chromem"`
	LLM     RagLLMConfig  `yaml:"llm"`
}

// StoreConfig represents store settings.
type StoreConfig struct {
	Type string `yaml:"type"`
}

// ChunkConfig represents chunk settings.
type ChunkConfig struct {
	Size    int `yaml:"size"`
	Overlap int `yaml:"overlap"`
}

// SearchConfig represents search settings.
type SearchConfig struct {
	Limit          int     `yaml:"limit"`
	Threshold      float64 `yaml:"threshold"`
	MultiQuery     int     `yaml:"multi_query"`
	DedupThreshold float64 `yaml:"dedup_threshold"`
}

// QdrantConfig represents Qdrant settings.
type QdrantConfig struct {
	ConnStr    string `yaml:"connstr"`
	Collection string `yaml:"collection"`
}

// ChromemConfig represents Chromem settings.
type ChromemConfig struct {
	DataDir    string `yaml:"data_dir"`
	Collection string `yaml:"collection"`
}

// RagLLMConfig represents RAG LLM settings.
type RagLLMConfig struct {
	BaseURL    string `yaml:"base_url"`
	APIKey     string `yaml:"api_key"`
	Model      string `yaml:"model"`
	VectorSize int    `yaml:"vector_size"`
}
