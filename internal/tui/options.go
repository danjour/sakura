package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"sakura/internal/agent"
	"sakura/internal/config"
	"sakura/internal/mcp"
	"sakura/internal/mediajobs"
	"sakura/internal/modelregistry"
	"sakura/internal/peermsg"
	"sakura/internal/providerconnect"
	"sakura/internal/providerhealth"
	"sakura/internal/providermodeldiscovery"
	"sakura/internal/sakuraruntime"
	"sakura/internal/sandbox"
	"sakura/internal/sessions"
	"sakura/internal/skills"
	"sakura/internal/tools"
	"sakura/internal/updatecheck"
	"sakura/internal/usage"
)

type Options struct {
	ResumeSessionID   string
	ShowResumePicker  bool
	ResumeSessionLock *sessions.SessionLock

	Cwd                         string
	PromptHistoryPath           string
	PromptHistoryErr            error
	Version                     string
	Commit                      string
	UpdateCheck                 func(context.Context, bool) (updatecheck.Result, bool)
	UpdateGitRunner             updatecheck.Runner
	UserConfigPath              string
	DoctorUserConfigPath        string
	ProjectConfigPath           string
	MemoryConfigDir             string
	ProviderName                string
	ModelName                   string
	ResumeKeepsFlagModel        bool
	ProviderProfile             config.ProviderProfile
	SavedProviders              []config.ProviderProfile
	FavoriteModels              []string
	RecentModels                []config.RecentModelEntry
	RecapsEnabled               bool
	ComposerPredictionsEnabled  bool
	LocalControl                config.LocalControlConfig
	ModelRoles                  map[string]string
	CompactionModel             string
	AutoCompactLimit            int
	AccountAutoSwitch           string
	OpenLastModel               bool
	LastModel                   config.LastModelEntry
	ApplyLastModelAtStart       bool
	PasteCollapse               config.PasteCollapse
	StatusLine                  config.StatusLineConfig
	StatusLineWarning           string
	SandboxWarning              string
	Provider                    sakuraruntime.Provider
	NewProvider                 func(config.ProviderProfile) (sakuraruntime.Provider, error)
	NewTurnSessionProvider      func(config.ProviderProfile, sakuraruntime.Provider) sakuraruntime.TurnSessionProvider
	ProbeProviderHealth         func(context.Context, providerhealth.Options) providerhealth.Result
	DiscoverProviderModels      func(context.Context, config.ProviderProfile) ([]providermodeldiscovery.Model, error)
	Connector                   providerconnect.Connector
	RuntimeMessageSink          func(tea.Msg)
	PrepareRunCompletionWarning func()
	RunCompletionWarning        func() string
	Registry                    *tools.Registry
	MediaCatalog                *agent.MediaCatalog
	VideoJobs                   *mediajobs.Tracker
	AwaitToolReadiness          func(context.Context)
	SessionStore                *sessions.Store
	SandboxStore                *sandbox.GrantStore
	MCPConfig                   config.MCPConfig
	MCPPermissionStore          *mcp.PermissionStore
	MCPTokenStore               *mcp.TokenStore
	MCPSkipped                  map[string]string
	MCPStatus                   func() []mcp.ServerStatus
	MCPReconnect                func(ctx context.Context, server string) error
	MCPCommand                  func(context.Context, []string) MCPCommandResult
	SandboxSetupCommand         func(context.Context) SandboxSetupCommandResult
	UsageTracker                *usage.Tracker
	SessionCompactor            SessionCompactor
	PrService                   *PrService
	PeerService                 *peermsg.Service

	AgentOptions         agent.Options
	PermissionJudgeModel string
	NewPermissionJudge   func(string) agent.PermissionJudge
	LoadSkills           func() []skills.Skill
	AllowEscalation      bool
	PermissionMode       agent.PermissionMode
	ReasoningEffort      modelregistry.ReasoningEffort
	ResponseStyle        string
	Theme                string
	SavedTheme           string
	Language             string
	SavedResponseStyle   string
	UserAgent            string

	Notify config.NotifyConfig

	KeyBindings config.KeyBindingsConfig

	STT                       config.STTConfig
	BuildDictationTranscriber func(cfg config.STTConfig, preferStreaming bool) (t Transcriber, streaming bool, err error)

	STTDownloadRoot string

	STTKeyStatus func(provider string) bool
	SaveSTTKey   func(provider, key string) error

	AltScreen bool
}

type MCPCommandResult struct {
	Config   config.MCPConfig
	Output   string
	Error    string
	ExitCode int
}

type SandboxSetupCommandResult struct {
	Output   string
	Error    string
	ExitCode int
}

type SetupSelection struct {
	CatalogID string
	Name      string
	BaseURL   string
	Model     string
	APIKey    string
}

type SetupResult struct {
	ConfigPath       string
	Provider         config.ProviderProfile
	KeyStoreFallback bool
}
