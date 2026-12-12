package tui

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	glamouransi "github.com/charmbracelet/glamour/ansi"
	glamourstyles "github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"

	"github.com/logico/sparkle-cli/internal/config"
	"github.com/logico/sparkle-cli/internal/feedback"
	"github.com/logico/sparkle-cli/internal/i18n"
	"github.com/logico/sparkle-cli/internal/models"
	"github.com/logico/sparkle-cli/internal/ollama"
	"github.com/logico/sparkle-cli/internal/profiler"
	"github.com/logico/sparkle-cli/internal/search"
	"github.com/logico/sparkle-cli/internal/slash"
)

const (
	idleThreshold          = 350 * time.Millisecond
	userBlockBackgroundHex = "#141414"
	requestTimeoutFallback = 30 * time.Second
	searchWarmupTimeout    = 12 * time.Second
	progressKeyRewrite     = "rewrite-query"
	progressKeySearch      = "search-request"
	progressKeyDownloads   = "downloads"
	progressKeyDownloadsBk = "downloads-backup"
	progressKeyDownloadURL = "download:"
	progressKeyChunking    = "chunk-selection"
	progressKeyTokenUsage  = "token-estimate"
	progressKeyTokenFinal  = "token-estimate-final"
	progressKeyReduction   = "token-reduction"
	progressKeyLLM         = "llm"
	progressKeyLLMSource   = "llm-source:"
	progressKeyCandidates  = "search-candidates"
	progressSubtaskBuild   = "build-context"
	progressSubtaskReply   = "process-response"
	downloadSourcesTaskKey = "download-sources"
)

type colorScheme struct {
	name       string
	bgBase     string
	bgRaised   string
	border     string
	text       string
	textMuted  string
	textSubtle string
	status     string
	accent     string
	accentSoft string
	success    string
	error      string
}

type tokenUsage struct {
	system  int
	content int
}

const (
	slashCommandExplain      = "/explain"
	slashCommandGenerateCode = "/generate-code"
	slashCommandSearch       = "/search"
	slashCommandCheat        = "/cheat"
	slashCommandFix          = "/fix"
	slashCommandConfig       = "/config"
	slashCommandHelp         = "/help"
	slashCommandModels       = "/models"
	slashCommandThemes       = "/themes"
)

type slashPillPalette struct {
	foreground string
	background string
}

var slashCommandPalettes = []slashPillPalette{
	{foreground: "#ffb86c", background: "#3a2414"},
	{foreground: "#78c4ff", background: "#13283f"},
	{foreground: "#966ff8", background: "#211c33"},
	{foreground: "#e6d55a", background: "#312b12"},
	{foreground: "#5fe08a", background: "#17311f"},
	{foreground: "#ff8a7a", background: "#3a1e1b"},
	{foreground: "#c7c7cf", background: "#2c2c31"},
	{foreground: "#7ee7c7", background: "#17342c"},
}

var numericCitationPattern = regexp.MustCompile(`\[(\d+(?:\s*,\s*\d+)*)\]`)

var nerdFontCitationGlyphs = map[int]string{
	1: "󰲠",
	2: "󰲢",
	3: "󰲤",
	4: "󰲦",
	5: "󰲨",
	6: "󰲪",
	7: "󰲬",
	8: "󰲮",
	9: "󰲰",
}

var slashCommandPaletteOverrides = map[string]slashPillPalette{
	slashCommandExplain: {foreground: "#966ff8", background: "#211c33"},
}

var slashCommandGlyphs = map[string]string{
	slashCommandExplain:      "󰔨",
	slashCommandGenerateCode: "",
	slashCommandSearch:       "",
	slashCommandCheat:        "󱃕",
	slashCommandFix:          "󰁨",
	slashCommandConfig:       "",
	slashCommandHelp:         "󰋖",
	slashCommandThemes:       "",
}

func (usage tokenUsage) total() int {
	return usage.system + usage.content
}

func resolveColorScheme(name string, themes map[string]config.Theme) colorScheme {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "default"
	}
	theme, ok := themes[name]
	if !ok {
		theme = config.BuiltinThemes()["default"]
		name = "default"
	}
	return colorScheme{
		name: name, bgBase: theme.BGBase, bgRaised: theme.BGRaised, border: theme.Border,
		text: theme.Text, textMuted: theme.TextMuted, textSubtle: theme.TextSubtle, status: theme.Status,
		accent: theme.Accent, accentSoft: theme.AccentSoft, success: theme.Success, error: theme.Error,
	}
}

type state string

type interactionMode string

type sourceMode string

const (
	stateReady          state           = "ready"
	stateStreaming      state           = "streaming"
	stateComplete       state           = "complete"
	stateSourceSelect   state           = "source-select"
	stateSourceLoading  state           = "source-loading"
	stateSourceView     state           = "source-view"
	modeNormal          interactionMode = "normal"
	modeReasoning       interactionMode = "reasoning"
	modeChat            interactionMode = "chat"
	sourceModeIdle      sourceMode      = "idle"
	sourceModeSelecting sourceMode      = "selecting"
	sourceModeViewing   sourceMode      = "viewing"
)

type messageBlock struct {
	role     string
	raw      string
	rendered string
	progress []search.ProgressUpdate
	diag     *searchDiagnostics
}

type searchDiagnostics struct {
	startedAt     time.Time
	finishedAt    time.Time
	compact       bool
	tasks         []diagnosticTask
	candidateURLs []string
}

type diagnosticTask struct {
	key        string
	title      string
	startedAt  time.Time
	finishedAt time.Time
	archived   bool
	subtasks   []diagnosticSubtask
}

type diagnosticSubtask struct {
	key        string
	title      string
	detail     string
	children   []diagnosticSubtask
	state      diagnosticState
	startedAt  time.Time
	finishedAt time.Time
}

type diagnosticState string

const (
	diagnosticTodo    diagnosticState = "todo"
	diagnosticWorking diagnosticState = "working"
	diagnosticDone    diagnosticState = "done"
	searchTaskSources string          = "search-sources"
	searchTaskProcess string          = "process-sources"
	searchTaskAnswer  string          = "generate-response"
)

type streamEvent struct {
	chunk          string
	preparedPrompt string
	preparedDocs   []search.Document
	preparedQuery  string
	searchQueries  []string
	cacheQuery     string
	cacheDocs      []search.Document
	progress       *search.ProgressUpdate
	err            error
	done           bool
}

type streamChunkMsg struct{ content string }
type streamPreparedMsg struct {
	prompt     string
	docs       []search.Document
	query      string
	queries    []string
	cacheQuery string
	cacheDocs  []search.Document
}
type streamProgressMsg struct{ update search.ProgressUpdate }
type streamDoneMsg struct{}
type streamErrMsg struct{ err error }
type cachePersistProgressMsg struct{ update search.ProgressUpdate }
type cachePersistDoneMsg struct{}
type idleTickMsg time.Time
type sourceLoadedMsg struct {
	document search.SourceDocument
	index    int
}
type sourceLoadErrMsg struct{ err error }
type sourceAnswerMsg struct {
	question string
	answer   string
}
type sourceAnswerErrMsg struct{ err error }

type requestStage string

const (
	requestStageSearch requestStage = "search"
	requestStageLLM    requestStage = "llm"
)

type searchPromptBuilder interface {
	Prepare(ctx context.Context, query string, searchQuery string, resolveSearchQuery search.SearchQueryResolver, onActivity func(), onProgress func(search.ProgressUpdate)) (search.PreparedPrompt, error)
	PersistSemanticCache(query string, documents []search.Document, onProgress func(search.ProgressUpdate)) <-chan struct{}
	FetchSource(ctx context.Context, sourceURL string, title string, onActivity func(), onProgress func(search.ProgressUpdate)) (search.SourceDocument, error)
}

type sourceSidebarTurn struct {
	role    string
	content string
}

type sourceSearchMatch struct {
	start int
	end   int
	line  int
}

type model struct {
	cfg                        config.Config
	client                     *ollama.Client
	state                      state
	input                      textinput.Model
	viewport                   viewport.Model
	sidebar                    viewport.Model
	spinner                    spinner.Model
	blocks                     []messageBlock
	sidebarTurns               []sourceSidebarTurn
	session                    []ollama.ChatMessage
	streamCh                   <-chan streamEvent
	cancel                     context.CancelFunc
	renderer                   *glamour.TermRenderer
	lastTokenAt                time.Time
	spinnerVisible             bool
	activeBlockIndex           int
	progressBlockIndex         int
	clipboardWrite             func(string) error
	openInEditor               func(*i18n.Localizer, string, string) tea.Cmd
	acceptedOutput             string
	exitCode                   int
	width                      int
	height                     int
	status                     string
	initialContext             string
	colors                     colorScheme
	styles                     styles
	searchBuilder              searchPromptBuilder
	feedbackStore              *feedback.Store
	profiler                   profiler.Tracker
	requesting                 bool
	userCanceled               bool
	llmTimerActive             bool
	llmTimerStartedAt          time.Time
	llmTimerPhase              string
	mode                       interactionMode
	reasoningExpanded          bool
	reasoningPulseStep         int
	pendingUserInput           string
	pendingSearchDocs          []search.Document
	pendingSearchOriginalQuery string
	pendingSearchQueries       []string
	pendingSearchCacheQuery    string
	pendingSearchCacheDocs     []search.Document
	cachePersistCh             <-chan tea.Msg
	lastSearchDocs             []search.Document
	lastSearchInteractionID    int64
	feedbackRating             feedback.Vote
	sourceMode                 sourceMode
	sourceSelectionIndex       int
	sourceDocument             *search.SourceDocument
	sourcePreviousState        state
	sourceSearchModalOpen      bool
	sourceSearchInput          textinput.Model
	sourceSearchQuery          string
	sourceSearchMatches        []sourceSearchMatch
	sourceSearchCurrent        int
	sourceSearchLineOffsets    []int
	sourceCancel               context.CancelFunc
	sourceBusy                 bool
	localizer                  *i18n.Localizer
	configPath                 string
	sessionLogger              *sessionLogger
	slashAutocompleteOpen      bool
	filteredSlashCommands      []string
	slashAutocompleteIndex     int
	slashAutocompletePrefix    string
	helpModalOpen              bool
	helpModalScroll            int
	chatModel                  string
	modelsProvider             models.Provider
	modelsOpen                 bool
	modelsLoading              bool
	modelsItems                []models.Model
	modelsFiltered             []models.Model
	modelsIndex                int
	modelsFilter               string
	modelsLoadErr              string
	themesOpen                 bool
	themesItems                []string
	themesFiltered             []string
	themesIndex                int
	themesFilter               string
}

func noOpActivity() {
	_ = struct{}{}
}

func noTimeoutTriggered() bool { return false }

type promptPreparationContext struct {
	ctx              context.Context
	resolvedPrompt   string
	requestModel     string
	expansion        slash.Expansion
	searchTouch      func()
	searchTimedOut   func() bool
	startSearchTimer func()
	setLLMTimedOut   func(func() bool)
	llmTimedOut      func() bool
	stopSearchTimer  func()
	streamCh         chan<- streamEvent
}

type styles struct {
	frame           lipgloss.Style
	conversation    lipgloss.Style
	assistantBlock  lipgloss.Style
	thinkingBlock   lipgloss.Style
	inputBox        lipgloss.Style
	help            lipgloss.Style
	error           lipgloss.Style
	status          lipgloss.Style
	userBlock       lipgloss.Style
	userText        lipgloss.Style
	progressPending lipgloss.Style
	progressDone    lipgloss.Style
	progressInfo    lipgloss.Style
	keyBinding      lipgloss.Style
	slashCommand    lipgloss.Style
	separator       lipgloss.Style
	statusIndicator lipgloss.Style
	modeIndicator   lipgloss.Style
}

func (m *model) userBlockBackground() string {
	if m.colors.name == "default" {
		return userBlockBackgroundHex
	}
	return m.colors.bgRaised
}

func (m *model) applyTheme(name string) {
	m.colors = resolveColorScheme(name, m.cfg.Themes)
	m.cfg.Theme = m.colors.name
	bgBase := lipgloss.Color(m.colors.bgBase)
	bgRaised := lipgloss.Color(m.colors.bgRaised)
	userBackground := lipgloss.Color(m.userBlockBackground())

	m.input.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.accent)).Background(bgRaised).Bold(true)
	m.input.TextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.text)).Background(bgRaised)
	m.input.PlaceholderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.textMuted)).Background(bgRaised)
	m.input.CompletionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.textMuted)).Background(bgRaised)
	m.sourceSearchInput.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.accent)).Background(bgRaised)
	m.sourceSearchInput.TextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.text)).Background(bgRaised)
	m.sourceSearchInput.PlaceholderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.textMuted)).Background(bgRaised)
	m.sourceSearchInput.Cursor.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.text)).Background(bgRaised)
	m.sourceSearchInput.Cursor.TextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.text)).Background(bgRaised)
	m.viewport.Style = m.viewport.Style.Background(bgBase)
	m.sidebar.Style = m.sidebar.Style.Background(bgRaised)
	m.spinner.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.success)).Background(bgBase)
	m.styles = styles{
		frame:           lipgloss.NewStyle().Padding(1, 2, 0, 2).Background(bgBase),
		conversation:    lipgloss.NewStyle().Background(bgBase),
		assistantBlock:  lipgloss.NewStyle().Background(bgBase),
		thinkingBlock:   lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.textSubtle)).Faint(true).Italic(true).Background(bgBase),
		inputBox:        lipgloss.NewStyle().BorderStyle(lipgloss.ThickBorder()).BorderLeft(true).BorderForeground(lipgloss.Color(m.colors.accent)).Padding(1, 0).PaddingLeft(2).Background(bgRaised),
		help:            lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.textMuted)).Background(bgBase),
		error:           lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.error)).Background(bgBase),
		status:          lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.status)).Background(bgBase),
		userBlock:       lipgloss.NewStyle().BorderStyle(lipgloss.ThickBorder()).BorderLeft(true).BorderForeground(lipgloss.Color(m.colors.accent)).Padding(1, 2).Background(userBackground),
		userText:        lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.text)).Background(userBackground),
		progressPending: lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.textSubtle)).Background(bgBase).Faint(true),
		progressDone:    lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.success)).Background(bgBase),
		progressInfo:    lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.status)).Background(bgBase),
		keyBinding:      lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.accent)).Background(bgBase),
		slashCommand:    lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.accentSoft)).Background(bgRaised).Bold(true),
		separator:       lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.border)).Background(bgBase),
		statusIndicator: lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.success)).Background(bgBase),
		modeIndicator:   lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.accent)).Background(bgRaised),
	}
	m.rebuildRenderer()
}

func Run(cfg config.Config, configPath string, initialContext string, tracker profiler.Tracker) (string, int, error) {
	tuiModel := newModelWithTracker(cfg, initialContext, tracker)
	tuiModel.configPath = configPath
	tuiModel.rebuildSearchRuntime()
	if cfg.Logs {
		logger, err := newSessionLogger(configPath)
		if err != nil {
			return "", 3, err
		}
		tuiModel.sessionLogger = logger
	}

	program := tea.NewProgram(tuiModel, tea.WithAltScreen())
	finalModel, err := program.Run()
	if err != nil {
		if tuiModel.sessionLogger != nil {
			_ = tuiModel.sessionLogger.close()
		}
		return "", 3, err
	}

	result, ok := finalModel.(model)
	if !ok {
		return "", 3, fmt.Errorf("unexpected final model type %T", finalModel)
	}
	if closeErr := closeModelRuntime(&result); closeErr != nil {
		return "", 3, closeErr
	}

	return result.acceptedOutput, result.exitCode, nil
}

func newModel(cfg config.Config, initialContext string) model {
	return newModelWithTracker(cfg, initialContext, profiler.Disabled())
}

func newModelWithTracker(cfg config.Config, initialContext string, tracker profiler.Tracker) model {
	if tracker == nil {
		tracker = profiler.Disabled()
	}
	if normalizedEditor, err := config.NormalizeEditor(cfg.Editor); err == nil {
		cfg.Editor = normalizedEditor
	}

	if len(cfg.Themes) == 0 {
		cfg.Themes = config.BuiltinThemes()
	}
	colors := resolveColorScheme(cfg.Theme, cfg.Themes)
	localizer := i18n.New()

	input := textinput.New()
	input.Prompt = ""
	input.SetValue(initialContext)
	input.CursorEnd()
	input.Focus()
	input.CharLimit = 0
	input.ShowSuggestions = true
	input.SetSuggestions(slashCommandSuggestions(cfg.Commands))

	sourceSearchInput := textinput.New()
	sourceSearchInput.Prompt = ""
	sourceSearchInput.Placeholder = ""
	sourceSearchInput.ShowSuggestions = false
	sourceSearchInput.CharLimit = 0

	vp := viewport.New(0, 0)
	sidebar := viewport.New(0, 0)
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	client := newProviderClient(cfg)
	searchBuilder := newSearchBuilder(cfg, client, tracker)

	model := model{
		cfg:                     cfg,
		client:                  client,
		state:                   stateReady,
		input:                   input,
		sourceSearchInput:       sourceSearchInput,
		viewport:                vp,
		sidebar:                 sidebar,
		spinner:                 sp,
		activeBlockIndex:        -1,
		progressBlockIndex:      -1,
		clipboardWrite:          writeClipboard,
		openInEditor:            editInExternalEditor,
		exitCode:                1,
		initialContext:          initialContext,
		colors:                  colors,
		searchBuilder:           searchBuilder,
		profiler:                tracker,
		feedbackRating:          feedback.VoteNeutral,
		status:                  localizer.Get("status.ready"),
		mode:                    modeNormal,
		reasoningExpanded:       false,
		reasoningPulseStep:      -1,
		localizer:               localizer,
		sourceSearchCurrent:     -1,
		slashAutocompleteOpen:   false,
		filteredSlashCommands:   []string{},
		slashAutocompleteIndex:  -1,
		slashAutocompletePrefix: "",
		chatModel:               strings.TrimSpace(cfg.Model),
		modelsProvider:          models.NewCatalogProvider(client),
		modelsIndex:             -1,
		themesIndex:             -1,
	}
	model.applyTheme(colors.name)
	model.refreshViewport()
	return model
}

func newProviderClient(cfg config.Config) *ollama.Client {
	providers := make(map[string]ollama.ProviderConfig, len(cfg.Providers))
	for name, provider := range cfg.Providers {
		providers[name] = ollama.ProviderConfig{
			Name:   name,
			Label:  provider.Label,
			Base:   provider.Base,
			Mode:   provider.Mode,
			APIKey: provider.APIKey,
			Models: provider.Models,
		}
	}
	if len(providers) == 0 {
		return ollama.NewClient(cfg.OllamaURL, cfg.Model, cfg.APIKey)
	}
	return ollama.NewMultiClient(providers, cfg.Model)
}

func newSearchBuilder(cfg config.Config, client *ollama.Client, tracker profiler.Tracker) searchPromptBuilder {
	return newSearchBuilderWithReputation(cfg, client, tracker, nil)
}

func newSearchBuilderWithReputation(cfg config.Config, client *ollama.Client, tracker profiler.Tracker, domainReputation search.DomainReputationProvider) searchPromptBuilder {
	options := []search.Option{
		search.WithEmbedder(client, cfg.SearchEmbeddingModel),
		search.WithProfiler(tracker),
		search.WithQdrantCache(search.QdrantConfig{
			Enabled:        cfg.QdrantEnabled,
			Host:           cfg.QdrantHost,
			Port:           cfg.QdrantPort,
			APIKey:         cfg.QdrantAPIKey,
			UseTLS:         cfg.QdrantUseTLS,
			Collection:     cfg.QdrantCollection,
			ScoreThreshold: cfg.QdrantScoreThreshold,
			TTLHours:       cfg.QdrantTTLHours,
			PoolSize:       cfg.QdrantPoolSize,
		}),
	}
	if domainReputation != nil {
		options = append(options, search.WithDomainReputation(domainReputation))
	}
	return search.NewService(cfg.SearchURL, options...)
}

func (m *model) rebuildSearchRuntime() {
	if closer, ok := m.searchBuilder.(io.Closer); ok {
		_ = closer.Close()
	}
	if m.feedbackStore != nil {
		_ = m.feedbackStore.Close()
		m.feedbackStore = nil
	}

	m.client = newProviderClient(m.cfg)
	m.modelsProvider = models.NewCatalogProvider(m.client)
	if trimmed := strings.TrimSpace(m.chatModel); trimmed == "" {
		m.chatModel = strings.TrimSpace(m.cfg.Model)
	}
	feedbackStore, err := feedback.Open(feedback.Options{
		ConfigPath:     m.configPath,
		Embedder:       m.client,
		EmbeddingModel: m.cfg.SearchEmbeddingModel,
		Qdrant: feedback.QdrantConfig{
			Enabled:    m.cfg.QdrantEnabled,
			Host:       m.cfg.QdrantHost,
			Port:       m.cfg.QdrantPort,
			APIKey:     m.cfg.QdrantAPIKey,
			UseTLS:     m.cfg.QdrantUseTLS,
			PoolSize:   m.cfg.QdrantPoolSize,
			Collection: m.cfg.QdrantCollection + "_experiences",
		},
	})
	if err == nil {
		m.feedbackStore = feedbackStore
	}
	m.searchBuilder = newSearchBuilderWithReputation(m.cfg, m.client, m.profiler, m.feedbackStore)
}

func (m *model) applyRuntimeConfig(cfg config.Config, configPath string) {
	if normalizedEditor, err := config.NormalizeEditor(cfg.Editor); err == nil {
		cfg.Editor = normalizedEditor
	}

	m.cfg = cfg
	m.configPath = strings.TrimSpace(configPath)
	m.applyTheme(cfg.Theme)
	m.rebuildSearchRuntime()
	m.input.SetSuggestions(slashCommandSuggestions(cfg.Commands))
}

func (m *model) logSessionEntry(label string, content string) {
	if m == nil || m.sessionLogger == nil {
		return
	}
	_ = m.sessionLogger.logEntry(label, content)
}

func (m model) Init() tea.Cmd {
	return textinput.Blink
}

func newMarkdownRenderer(colors colorScheme, wrap int) (*glamour.TermRenderer, error) {
	if wrap < 20 {
		wrap = 20
	}

	return glamour.NewTermRenderer(
		glamour.WithStyles(markdownStyleConfig(colors)),
		glamour.WithWordWrap(wrap),
	)
}

func markdownStyleConfig(colors colorScheme) glamouransi.StyleConfig {
	style := glamourstyles.DarkStyleConfig
	style.Document.Color = stringPtr(colors.text)
	style.Heading.Color = stringPtr(colors.accentSoft)
	style.Heading.Bold = boolPtr(true)
	style.Heading.Upper = boolPtr(true)

	clearHeadingPrefix := func(block *glamouransi.StyleBlock, color string) {
		block.Prefix = ""
		block.Suffix = ""
		block.Color = stringPtr(color)
		block.Bold = boolPtr(true)
		block.Upper = boolPtr(true)
	}

	clearHeadingPrefix(&style.H1, colors.accentSoft)
	style.H1.BackgroundColor = nil
	style.H1.Underline = boolPtr(true)

	clearHeadingPrefix(&style.H2, colors.accent)
	clearHeadingPrefix(&style.H3, colors.accent)
	clearHeadingPrefix(&style.H4, colors.accent)
	clearHeadingPrefix(&style.H5, colors.accent)
	clearHeadingPrefix(&style.H6, colors.accent)

	return style
}

func stringPtr(value string) *string {
	return &value
}

func boolPtr(value bool) *bool {
	return &value
}

func (m *model) appendBlock(role, content string) {
	block := messageBlock{role: role, raw: content}
	m.renderBlock(&block)
	m.blocks = append(m.blocks, block)
	m.refreshViewport()
}

func (m *model) appendProgressBlock() {
	block := messageBlock{role: "progress", progress: []search.ProgressUpdate{}, diag: m.newSearchDiagnostics(time.Now())}
	m.renderBlock(&block)
	m.blocks = append(m.blocks, block)
	m.progressBlockIndex = len(m.blocks) - 1
	m.refreshViewport()
}

func (m *model) clearConversation() tea.Cmd {
	if m.requesting {
		return nil
	}

	m.blocks = nil
	m.sidebarTurns = nil
	m.session = nil
	m.streamCh = nil
	m.cancel = nil
	m.activeBlockIndex = -1
	m.progressBlockIndex = -1
	m.pendingUserInput = ""
	m.lastSearchDocs = nil
	m.lastSearchInteractionID = 0
	m.feedbackRating = feedback.VoteNeutral
	m.sourceMode = sourceModeIdle
	m.sourceSelectionIndex = 0
	m.sourceDocument = nil
	m.resetSourceSearch()
	m.sourcePreviousState = stateReady
	m.sourceBusy = false
	if m.sourceCancel != nil {
		m.sourceCancel()
		m.sourceCancel = nil
	}
	m.spinnerVisible = false
	m.userCanceled = false
	m.llmTimerActive = false
	m.llmTimerStartedAt = time.Time{}
	m.llmTimerPhase = ""
	m.reasoningPulseStep = -1
	m.state = stateReady
	m.refreshViewport()
	m.refreshSidebar()
	m.setStatus(m.localizer.Get("status.messages_cleared"))
	return nil
}

func (m *model) updateBlock(index int, content string) {
	if index < 0 || index >= len(m.blocks) {
		return
	}
	m.blocks[index].raw = content
	m.renderBlock(&m.blocks[index])
	m.refreshViewport()
}

func (m *model) renderBlock(block *messageBlock) {
	header := m.renderBlockHeader(block.role)
	renderedContent := ""
	if block.role == "progress" {
		renderedContent = m.renderProgressContent(block.progress, block.diag)
	} else {
		content := strings.TrimSpace(block.raw)
		renderedContent = m.renderBlockContent(block.role, content)
	}

	switch {
	case header == "":
		block.rendered = renderedContent
	case renderedContent == "":
		block.rendered = header
	default:
		block.rendered = header + "\n" + renderedContent
	}
}

func (m *model) renderBlockHeader(role string) string {
	return ""
}

func (m *model) renderBlockContent(role, content string) string {
	if content == "" {
		return ""
	}

	switch role {
	case "user":
		return m.renderUserBlockContent(content)
	case "error":
		return m.styles.error.Render(content)
	case "assistant":
		return m.renderAssistantContent(content)
	}

	return m.renderAssistantContent(content)
}

func (m *model) newSearchDiagnostics(now time.Time) *searchDiagnostics {
	return &searchDiagnostics{
		startedAt: now,
		tasks: []diagnosticTask{
			{
				key:   searchTaskSources,
				title: m.localizer.Get("progress.searching_sources"),
				subtasks: []diagnosticSubtask{
					{key: search.CacheLookupKey(), title: m.localizer.Get("progress.checking_cache"), state: diagnosticTodo},
					{key: progressKeyRewrite, title: m.localizer.Get("progress.rewrite_query"), state: diagnosticTodo},
					{key: progressKeySearch, title: m.localizer.Get("progress.searching_sources"), state: diagnosticTodo},
					{key: downloadSourcesTaskKey, title: m.localizer.Get("progress.downloading_sources"), state: diagnosticTodo},
				},
			},
			{
				key:   searchTaskProcess,
				title: m.localizer.Get("progress.processing_sources"),
				subtasks: []diagnosticSubtask{
					{key: "rank-sources", title: m.localizer.Get("progress.ranking_sources"), state: diagnosticTodo},
					{key: progressSubtaskBuild, title: m.localizer.Get("progress.prepare_context"), state: diagnosticTodo},
					{key: search.CachePersistKey(), title: m.localizer.Get("progress.saving_cache"), state: diagnosticTodo},
				},
			},
			{
				key:   searchTaskAnswer,
				title: m.localizer.Get("progress.process_response"),
				subtasks: []diagnosticSubtask{
					{key: progressSubtaskReply, title: m.localizer.Get("progress.process_response"), state: diagnosticTodo},
				},
			},
		},
	}
}

func (d *searchDiagnostics) freeze(now time.Time) {
	if d == nil {
		return
	}
	if d.startedAt.IsZero() {
		d.startedAt = now
	}
	if d.finishedAt.IsZero() {
		d.finishedAt = now
	}
	for index := range d.tasks {
		task := &d.tasks[index]
		if task.startedAt.IsZero() {
			continue
		}
		if task.finishedAt.IsZero() {
			task.finishedAt = now
		}
		for subIndex := range task.subtasks {
			subtask := &task.subtasks[subIndex]
			if subtask.state == diagnosticWorking && subtask.finishedAt.IsZero() {
				subtask.finishedAt = now
			}
		}
	}
}

func (d *searchDiagnostics) markContextReady(now time.Time) {
	d.applyState(searchTaskProcess, progressSubtaskBuild, search.ProgressDone, now)
}

func (d *searchDiagnostics) markResponseStarted(now time.Time) {
	d.applyState(searchTaskAnswer, progressSubtaskReply, search.ProgressDone, now)
	d.freeze(now)
	d.compact = true
	for index := range d.tasks {
		if !d.tasks[index].startedAt.IsZero() {
			d.tasks[index].archived = true
		}
	}
}

func (d *searchDiagnostics) apply(update search.ProgressUpdate, now time.Time) {
	if d == nil {
		return
	}

	switch {
	case update.Key == search.CacheLookupKey():
		d.applyState(searchTaskSources, search.CacheLookupKey(), update.State, now)
		if update.State == search.ProgressDone {
			d.applyState(searchTaskSources, progressKeyRewrite, search.ProgressDone, now)
			d.applyState(searchTaskSources, progressKeySearch, search.ProgressDone, now)
			d.applyState(searchTaskSources, downloadSourcesTaskKey, search.ProgressDone, now)
		}
	case update.Key == progressKeyRewrite:
		d.applyState(searchTaskSources, progressKeyRewrite, update.State, now)
	case update.Key == progressKeySearch:
		d.applyState(searchTaskSources, progressKeySearch, update.State, now)
	case update.Key == progressKeyDownloads || update.Key == progressKeyDownloadsBk || strings.HasPrefix(update.Key, progressKeyDownloadURL):
		d.applyDownloadDetail(update)
		state := update.State
		if update.Key != progressKeyDownloads || update.State == search.ProgressInfo {
			state = search.ProgressPending
		}
		d.applyState(searchTaskSources, downloadSourcesTaskKey, state, now)
	case update.Key == progressKeyChunking:
		d.applyState(searchTaskProcess, "rank-sources", update.State, now)
	case update.Key == search.CachePersistKey():
		d.applyState(searchTaskProcess, search.CachePersistKey(), update.State, now)
	case update.Key == progressKeyTokenUsage || update.Key == progressKeyReduction || update.Key == progressKeyTokenFinal || strings.HasPrefix(update.Key, progressKeyLLMSource):
		d.applyState(searchTaskProcess, progressSubtaskBuild, search.ProgressPending, now)
	case update.Key == progressKeyLLM:
		d.applyState(searchTaskAnswer, progressSubtaskReply, update.State, now)
	case update.Key == progressKeyCandidates:
		if update.State == search.ProgressInfo && strings.TrimSpace(update.Text) != "" {
			d.candidateURLs = strings.Split(strings.TrimSpace(update.Text), "\n")
		}
	}
}

func (d *searchDiagnostics) applyDownloadDetail(update search.ProgressUpdate) {
	_, subtask := d.lookup(searchTaskSources, downloadSourcesTaskKey)
	if subtask == nil {
		return
	}
	if update.Key != progressKeyDownloads {
		return
	}
	if update.State == search.ProgressDone {
		for i := range subtask.children {
			subtask.children[i].state = diagnosticDone
		}
		return
	}
	if len(subtask.children) > 0 {
		return
	}
	detail := extractDownloadDiagnosticDetail(update.Text)
	if detail == "" {
		return
	}
	queries := strings.Split(detail, ", ")
	subtask.children = make([]diagnosticSubtask, 0, len(queries))
	for _, q := range queries {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		subtask.children = append(subtask.children, diagnosticSubtask{
			key:   "query:" + q,
			title: q,
			state: diagnosticWorking,
		})
	}
}

func (d *searchDiagnostics) applyState(taskKey, subtaskKey string, state search.ProgressState, now time.Time) {
	task, subtask := d.lookup(taskKey, subtaskKey)
	if task == nil || subtask == nil {
		return
	}
	if task.startedAt.IsZero() {
		task.startedAt = now
	}
	task.archived = false
	d.activate(taskKey)
	if subtask.startedAt.IsZero() {
		subtask.startedAt = now
	}

	switch state {
	case search.ProgressDone:
		subtask.state = diagnosticDone
		subtask.finishedAt = now
	default:
		if subtask.state != diagnosticDone {
			subtask.state = diagnosticWorking
		}
	}

	if task.isDone() {
		task.finishedAt = now
	}
}

func (d *searchDiagnostics) activate(taskKey string) {
	activeIndex := -1
	for index := range d.tasks {
		if d.tasks[index].key == taskKey {
			activeIndex = index
			break
		}
	}
	if activeIndex < 0 {
		return
	}
	for index := range d.tasks {
		if index < activeIndex && d.tasks[index].isDone() {
			d.tasks[index].archived = true
		}
		if index == activeIndex {
			d.tasks[index].archived = false
		}
	}
}

func (d *searchDiagnostics) lookup(taskKey, subtaskKey string) (*diagnosticTask, *diagnosticSubtask) {
	for taskIndex := range d.tasks {
		task := &d.tasks[taskIndex]
		if task.key != taskKey {
			continue
		}
		for subtaskIndex := range task.subtasks {
			subtask := &task.subtasks[subtaskIndex]
			if subtask.key == subtaskKey {
				return task, subtask
			}
		}
		return task, nil
	}
	return nil, nil
}

func (t diagnosticTask) isDone() bool {
	if len(t.subtasks) == 0 {
		return !t.finishedAt.IsZero()
	}
	for _, subtask := range t.subtasks {
		if subtask.state != diagnosticDone {
			return false
		}
	}
	return true
}

func (t diagnosticTask) visible() bool {
	if !t.startedAt.IsZero() || t.archived {
		return true
	}
	for _, subtask := range t.subtasks {
		if subtask.state != diagnosticTodo {
			return true
		}
	}
	return false
}

func (d *searchDiagnostics) elapsed(now time.Time) time.Duration {
	if d == nil || d.startedAt.IsZero() {
		return 0
	}
	end := now
	if !d.finishedAt.IsZero() {
		end = d.finishedAt
	}
	if end.Before(d.startedAt) {
		return 0
	}
	return end.Sub(d.startedAt)
}

func (t diagnosticTask) elapsed(now time.Time) time.Duration {
	if t.startedAt.IsZero() {
		return 0
	}
	end := now
	if !t.finishedAt.IsZero() {
		end = t.finishedAt
	}
	if end.Before(t.startedAt) {
		return 0
	}
	return end.Sub(t.startedAt)
}

func formatElapsedSeconds(elapsed time.Duration) string {
	if elapsed <= 0 {
		return "0s"
	}
	return fmt.Sprintf("%ds", int(elapsed.Round(time.Second)/time.Second))
}

func (m *model) renderSearchDiagnostics(diag *searchDiagnostics, now time.Time) string {
	if diag == nil {
		return ""
	}

	width := m.contentWidth()
	activeGlyph := lipgloss.NewStyle().Foreground(lipgloss.Color("#3cad88")).Background(lipgloss.Color(m.colors.bgBase)).Bold(true)
	activeText := lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.text)).Background(lipgloss.Color(m.colors.bgBase))
	archivedStyle := m.styles.progressPending
	workingSubtask := lipgloss.NewStyle().Foreground(lipgloss.Color(m.colors.text)).Background(lipgloss.Color(m.colors.bgBase))

	lines := []string{m.styles.progressInfo.Width(width).Render(m.wrapParagraph(fmt.Sprintf(m.localizer.Get("progress.total_time"), formatElapsedSeconds(diag.elapsed(now))), width))}
	for _, task := range diag.tasks {
		if !task.visible() {
			continue
		}

		headerText := task.title + " (" + formatElapsedSeconds(task.elapsed(now)) + ")"
		switch {
		case task.archived:
			lines = append(lines, archivedStyle.Width(width).Render(m.wrapParagraph("⬢ "+headerText, width)))
		default:
			glyphWidth := lipgloss.Width("⬢ ")
			textWidth := max(1, width-glyphWidth)
			line := activeGlyph.Render("⬢ ") + activeText.Width(textWidth).Render(m.wrapParagraph(headerText, textWidth))
			lines = append(lines, line)
		}

		for _, subtask := range task.subtasks {
			if diag.compact && task.archived {
				continue
			}
			lines = append(lines, m.renderDiagnosticSubtaskLines(subtask, width, archivedStyle, workingSubtask)...)
		}
	}

	if len(diag.candidateURLs) > 0 {
		lines = append(lines, m.styles.progressPending.Width(width).Render(m.wrapParagraph("  "+fmt.Sprintf(m.localizer.Get("progress.candidates"), len(diag.candidateURLs)), width)))
		for _, u := range diag.candidateURLs {
			lines = append(lines, m.styles.progressPending.Width(width).Render(m.wrapParagraph("    · "+u, width)))
		}
	}

	return strings.Join(lines, "\n")
}

func (m *model) renderDiagnosticSubtaskLines(subtask diagnosticSubtask, width int, archivedStyle, workingStyle lipgloss.Style) []string {
	icon, style := diagnosticIcon(subtask.state, m.styles.progressPending, workingStyle)
	lines := []string{style.Width(width).Render(m.wrapParagraph("  "+icon+" "+renderDiagnosticSubtaskTitle(subtask), width))}
	for _, child := range subtask.children {
		childIcon, childStyle := diagnosticIcon(child.state, m.styles.progressPending, workingStyle)
		if child.state == diagnosticDone {
			childStyle = archivedStyle
		}
		lines = append(lines, childStyle.Width(width).Render(m.wrapParagraph("    "+childIcon+" "+child.title, width)))
	}
	return lines
}

func diagnosticIcon(state diagnosticState, pendingStyle, workingStyle lipgloss.Style) (string, lipgloss.Style) {
	switch state {
	case diagnosticDone:
		return "⊠", pendingStyle
	case diagnosticWorking:
		return "⊡", workingStyle
	default:
		return "☐", pendingStyle
	}
}

func renderDiagnosticSubtaskTitle(subtask diagnosticSubtask) string {
	title := subtask.title
	detail := strings.TrimSpace(subtask.detail)
	if detail == "" {
		return title
	}
	return title + " [" + detail + "]"
}

func extractDownloadDiagnosticDetail(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	start := strings.LastIndex(trimmed, "[")
	end := strings.LastIndex(trimmed, "]")
	if start < 0 || end <= start {
		return ""
	}
	return strings.TrimSpace(trimmed[start+1 : end])
}

func (m *model) renderProgressContent(lines []search.ProgressUpdate, diag *searchDiagnostics) string {
	if diag != nil {
		return m.renderSearchDiagnostics(diag, time.Now())
	}

	if len(lines) == 0 {
		return ""
	}

	rendered := make([]string, 0, len(lines))
	for _, line := range lines {
		if !shouldRenderProgressDiagnostic(line) {
			continue
		}
		text := strings.TrimSpace(line.Text)
		wrapped := m.wrapParagraph(text, m.contentWidth())
		rendered = append(rendered, m.styles.progressPending.Width(m.contentWidth()).Render(wrapped))
	}

	return strings.Join(rendered, "\n")
}

func shouldRenderProgressDiagnostic(line search.ProgressUpdate) bool {
	if strings.TrimSpace(line.Text) == "" {
		return false
	}

	switch line.Key {
	case "downloads":
		return line.State == search.ProgressDone
	case "token-estimate", "token-estimate-final":
		return true
	default:
		return false
	}
}

func (m *model) updateProgress(update search.ProgressUpdate) {
	if m.progressBlockIndex < 0 || m.progressBlockIndex >= len(m.blocks) || m.blocks[m.progressBlockIndex].role != "progress" {
		m.appendProgressBlock()
	}

	block := &m.blocks[m.progressBlockIndex]
	if block.diag != nil && !block.diag.compact {
		block.diag.apply(update, time.Now())
	}
	for index := range block.progress {
		if block.progress[index].Key != update.Key {
			continue
		}
		block.progress[index] = update
		m.renderBlock(block)
		m.refreshViewport()
		return
	}

	block.progress = append(block.progress, update)
	m.renderBlock(block)
	m.refreshViewport()
}

func (m *model) currentProgressBlock() *messageBlock {
	if m.progressBlockIndex < 0 || m.progressBlockIndex >= len(m.blocks) {
		return nil
	}
	if m.blocks[m.progressBlockIndex].role != "progress" {
		return nil
	}
	return &m.blocks[m.progressBlockIndex]
}

func (m *model) markSearchContextReady() {
	block := m.currentProgressBlock()
	if block == nil || block.diag == nil {
		return
	}
	block.diag.markContextReady(time.Now())
	m.renderBlock(block)
	m.refreshViewport()
}

func (m *model) markSearchResponseStarted() {
	block := m.currentProgressBlock()
	if block == nil || block.diag == nil {
		return
	}
	block.diag.markResponseStarted(time.Now())
	m.renderBlock(block)
	m.refreshViewport()
}

func (m *model) freezeProgressDiagnostics() {
	block := m.currentProgressBlock()
	if block == nil || block.diag == nil {
		return
	}
	block.diag.freeze(time.Now())
	m.renderBlock(block)
	m.refreshViewport()
}

func (m *model) startLLMTimer(phase string) {
	m.llmTimerActive = true
	m.llmTimerStartedAt = time.Now()
	m.llmTimerPhase = phase
	m.refreshLLMTimerDisplay()
}

func (m *model) setLLMTimerPhase(phase string) {
	if !m.llmTimerActive {
		return
	}
	m.llmTimerPhase = phase
	m.refreshLLMTimerDisplay()
}

func (m *model) stopLLMTimer() {
	if !m.llmTimerActive {
		return
	}
	elapsed := time.Since(m.llmTimerStartedAt).Round(time.Second)
	if elapsed < 0 {
		elapsed = 0
	}
	if m.progressBlockIndex >= 0 {
		m.updateProgress(search.ProgressUpdate{Key: "llm-elapsed", Kind: search.ProgressKindLLM, Text: fmt.Sprintf(m.localizer.Get("progress.llm_total"), int(elapsed/time.Second)), State: search.ProgressDone})
	}
	m.llmTimerActive = false
	m.llmTimerStartedAt = time.Time{}
	m.llmTimerPhase = ""
}

func (m *model) refreshLLMTimerDisplay() {
	if !m.llmTimerActive {
		return
	}
	elapsed := time.Since(m.llmTimerStartedAt).Round(time.Second)
	if elapsed < 0 {
		elapsed = 0
	}
	seconds := int(elapsed / time.Second)
	phase := strings.TrimSpace(m.llmTimerPhase)
	if phase == "" {
		phase = m.localizer.Get("status.querying_ollama")
	}
	m.setStatus(fmt.Sprintf("%s... (%ds)", phase, seconds))
	if m.progressBlockIndex >= 0 {
		m.updateProgress(search.ProgressUpdate{Key: "llm-elapsed", Kind: search.ProgressKindLLM, Text: fmt.Sprintf(m.localizer.Get("progress.llm_elapsed"), seconds), State: search.ProgressInfo})
	}
}

func (m *model) renderAssistantContent(content string) string {
	return m.renderAssistantContentWithWidth(content, m.contentWidth(), m.colors.bgBase)
}

func (m *model) renderAssistantContentWithWidth(content string, width int, background string) string {
	thought, answer, active := splitThinkingOutput(content)
	sections := make([]string, 0, 2)

	if active {
		sections = append(sections, m.renderThinkingContentWithWidth(thought, width, background))
	}

	display := content
	if active {
		display = answer
	}
	display = replaceCitationMarkersWithGlyphs(display)
	if strings.TrimSpace(display) != "" {
		sections = append(sections, m.renderMarkdownContentWithWidth(display, width, background))
	}

	separator := "\n"
	if active && m.reasoningExpanded {
		separator = "\n\n"
	}
	return strings.Join(sections, separator)
}

func (m *model) renderMarkdownContent(content string) string {
	return m.renderMarkdownContentWithWidth(content, m.contentWidth(), m.colors.bgBase)
}

func (m *model) renderThinkingContentWithWidth(content string, width int, background string) string {
	if !m.reasoningExpanded {
		return m.renderThinkingPlaceholderWithWidth(width, background)
	}

	wrapped := m.wrapParagraph(strings.TrimSpace(content), width)
	style := m.styles.thinkingBlock.Background(lipgloss.Color(background)).Width(width)
	return style.Render(wrapped)
}

func (m *model) renderThinkingPlaceholderWithWidth(width int, background string) string {
	placeholder := strings.TrimSpace(m.localizer.Get("reasoning.placeholder"))
	if placeholder == "" {
		placeholder = "Reasoning..."
	}

	baseStyle := m.styles.thinkingBlock.Background(lipgloss.Color(background)).Bold(true).Italic(true)
	highlightStyle := baseStyle.Foreground(lipgloss.Color(m.colors.textMuted)).Faint(false)

	pulseRuneIndex := -1
	if m.requesting {
		pulseRuneIndex = reasoningLetterRuneIndex(placeholder, m.reasoningPulseStep)
	}

	var animated strings.Builder
	animated.WriteString(baseStyle.Inline(true).Render("󰧑 "))

	runes := []rune(placeholder)
	for index, value := range runes {
		if index == pulseRuneIndex {
			animated.WriteString(highlightStyle.Inline(true).Render(string(value)))
			continue
		}
		animated.WriteString(baseStyle.Inline(true).Render(string(value)))
	}

	wrapped := m.wrapParagraph(animated.String(), width)
	spaced := wrapped + "\n"
	return baseStyle.Width(width).Render(spaced)
}

func reasoningLetterRuneIndex(text string, step int) int {
	if step < 0 {
		return -1
	}

	runes := []rune(text)
	letterCount := 0
	for index, value := range runes {
		if !unicode.IsLetter(value) {
			continue
		}
		if letterCount == step {
			return index
		}
		letterCount++
	}

	return -1
}

func countLetters(text string) int {
	total := 0
	for _, value := range text {
		if unicode.IsLetter(value) {
			total++
		}
	}
	return total
}

func (m *model) advanceReasoningPulse(raw string) {
	thought, answer, active := splitThinkingOutput(raw)
	if !active || strings.TrimSpace(thought) == "" || strings.TrimSpace(answer) != "" {
		m.reasoningPulseStep = -1
		return
	}

	placeholder := strings.TrimSpace(m.localizer.Get("reasoning.placeholder"))
	if placeholder == "" {
		placeholder = "Reasoning..."
	}

	letters := countLetters(placeholder)
	if letters <= 0 {
		m.reasoningPulseStep = -1
		return
	}

	m.reasoningPulseStep = (m.reasoningPulseStep + 1) % letters
}

func (m *model) renderMarkdownContentWithWidth(content string, width int, background string) string {
	if width <= 0 {
		width = 20
	}
	renderer := m.renderer
	if renderer == nil || width != m.contentWidth() {
		var err error
		renderer, err = newMarkdownRenderer(m.colors, width)
		if err != nil {
			renderer = nil
		}
	}
	if renderer == nil {
		wrapped := m.wrapParagraph(content, width)
		return lipgloss.NewStyle().Background(lipgloss.Color(background)).Width(width).Render(wrapped)
	}

	rendered, err := renderer.Render(content)
	if err != nil {
		wrapped := m.wrapParagraph(content, width)
		return lipgloss.NewStyle().Background(lipgloss.Color(background)).Width(width).Render(wrapped)
	}

	normalized := normalizeRenderedContent(rendered, 2)
	cleaned := stripANSIBackgroundCodes(normalized)
	prepared := m.renderAssistantWithBackground(cleaned, background)
	return lipgloss.NewStyle().Background(lipgloss.Color(background)).Width(width).Render(prepared)
}

func (m model) renderAssistantWithBaseBackground(content string) string {
	return m.renderAssistantWithBackground(content, m.colors.bgBase)
}

func (m model) renderAssistantWithBackground(content string, backgroundHex string) string {
	if content == "" {
		return ""
	}

	background := ansiTrueColorBackgroundSequence(backgroundHex)
	if background == "" {
		return content
	}

	prefix := "\x1b[0;" + background + "m"
	content = strings.ReplaceAll(content, "\x1b[m", prefix)
	content = strings.ReplaceAll(content, "\x1b[0m", prefix)
	content = strings.ReplaceAll(content, "\n", prefix+"\n"+prefix)

	if !strings.HasPrefix(content, prefix) {
		content = prefix + content
	}
	if !strings.HasSuffix(content, prefix) {
		content += prefix
	}

	return content
}

func ansiTrueColorBackgroundSequence(hex string) string {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return ""
	}

	r, err := strconv.ParseInt(hex[0:2], 16, 0)
	if err != nil {
		return ""
	}
	g, err := strconv.ParseInt(hex[2:4], 16, 0)
	if err != nil {
		return ""
	}
	b, err := strconv.ParseInt(hex[4:6], 16, 0)
	if err != nil {
		return ""
	}

	return fmt.Sprintf("48;2;%d;%d;%d", r, g, b)
}

func (m *model) renderUserBlockContent(content string) string {
	return m.renderUserBlockContentWithWidth(content, m.contentWidth())
}

func (m *model) renderUserBlockContentWithWidth(content string, width int) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ""
	}
	command, remainder, ok := exactSlashCommand(trimmed, m.cfg.Commands)
	var rendered string
	if !ok {
		rendered = m.styles.userText.Render(trimmed)
	} else {
		remainder = strings.TrimLeftFunc(remainder, unicode.IsSpace)
		if remainder == "" {
			rendered = m.renderSlashCommandPill(command, m.userBlockBackground())
		} else {
			rendered = m.renderSlashCommandPill(command, m.userBlockBackground()) + " " + m.styles.userText.Render(remainder)
		}
	}

	contentWidth := width - m.styles.userBlock.GetHorizontalFrameSize()
	if contentWidth < 1 {
		contentWidth = 1
	}
	wrapped := m.wrapParagraph(rendered, contentWidth)
	wrapped = truncateToLines(wrapped, 3)
	return m.styles.userBlock.Width(width).Render(wrapped)
}

func (m model) renderSlashCommandPill(command, surroundingBackground string) string {
	palette := slashCommandPaletteFor(command)
	separator := lipgloss.NewStyle().Foreground(lipgloss.Color(palette.background)).Background(lipgloss.Color(surroundingBackground))
	label := lipgloss.NewStyle().Foreground(lipgloss.Color(palette.foreground)).Background(lipgloss.Color(palette.background)).Bold(true)
	return separator.Render("") + label.Render(" "+slashCommandLabel(command)+" ") + separator.Render("")
}

func slashCommandLabel(command string) string {
	normalized := strings.ToLower(strings.TrimSpace(command))
	if glyph, ok := slashCommandGlyphs[normalized]; ok {
		return glyph + " " + normalized
	}
	return normalized
}

func slashCommandPaletteFor(command string) slashPillPalette {
	normalized := strings.ToLower(strings.TrimSpace(command))
	if palette, ok := slashCommandPaletteOverrides[normalized]; ok {
		return palette
	}

	if len(slashCommandPalettes) == 0 {
		return slashPillPalette{foreground: "#181818", background: "#81a1c1"}
	}

	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(normalized))
	index := int(hasher.Sum32() % uint32(len(slashCommandPalettes)))
	return slashCommandPalettes[index]
}

func splitThinkingOutput(content string) (string, string, bool) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	trimmed := strings.TrimSpace(normalized)
	if trimmed == "" {
		return "", "", false
	}

	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "<think>") {
		remainder := trimmed[len("<think>"):]
		closingTag := "</think>"
		end := strings.Index(strings.ToLower(remainder), closingTag)
		if end < 0 {
			return strings.TrimSpace(remainder), "", true
		}
		return strings.TrimSpace(remainder[:end]), strings.TrimSpace(remainder[end+len(closingTag):]), true
	}

	if strings.HasPrefix(lower, "<|channel") || strings.HasPrefix(lower, "<channel") {
		index := strings.Index(lower, "thought\n")
		if index < 0 {
			return "", "", true
		}

		remainder := trimmed[index+len("thought\n"):]
		end, tagLen := findThinkingBoundary(strings.ToLower(remainder))
		if end < 0 {
			return strings.TrimSpace(remainder), "", true
		}
		return strings.TrimSpace(remainder[:end]), strings.TrimSpace(remainder[end+tagLen:]), true
	}

	return "", trimmed, false
}

func findThinkingBoundary(value string) (int, int) {
	tags := []string{"<channel|>", "<|channel|>", "<|/channel|>", "<|end|>"}
	bestIndex := -1
	bestLength := 0
	for _, tag := range tags {
		index := strings.Index(value, tag)
		if index < 0 {
			continue
		}
		if bestIndex == -1 || index < bestIndex {
			bestIndex = index
			bestLength = len(tag)
		}
	}
	return bestIndex, bestLength
}

func stripThinkingToken(prompt string) string {
	trimmed := strings.TrimSpace(prompt)
	if strings.HasPrefix(trimmed, "<|think|>") {
		return strings.TrimSpace(strings.TrimPrefix(trimmed, "<|think|>"))
	}
	return trimmed
}

func (m *model) toggleReasoningView() tea.Cmd {
	m.reasoningExpanded = !m.reasoningExpanded
	for index := range m.blocks {
		if m.blocks[index].role != "assistant" {
			continue
		}
		if _, _, active := splitThinkingOutput(m.blocks[index].raw); !active {
			continue
		}
		m.renderBlock(&m.blocks[index])
	}
	m.refreshViewport()
	if m.reasoningExpanded {
		m.setStatus(m.localizer.Get("status.reasoning_expanded"))
	} else {
		m.setStatus(m.localizer.Get("status.reasoning_collapsed"))
	}
	return nil
}

func replaceCitationMarkersWithGlyphs(content string) string {
	if strings.TrimSpace(content) == "" {
		return content
	}

	return numericCitationPattern.ReplaceAllStringFunc(content, func(match string) string {
		groups := numericCitationPattern.FindStringSubmatch(match)
		if len(groups) != 2 {
			return match
		}

		parts := strings.Split(groups[1], ",")
		glyphs := make([]string, 0, len(parts))
		for _, part := range parts {
			index, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				return match
			}
			glyph, ok := nerdFontCitationGlyphs[index]
			if !ok {
				return match
			}
			glyphs = append(glyphs, glyph)
		}

		return strings.Join(glyphs, " ")
	})
}

func hasCitationMarkers(content string) bool {
	return numericCitationPattern.MatchString(content)
}

func (m *model) buildSyntheticSourcesList(documents []search.Document) string {
	indexes := make([]int, 0, len(documents))
	for index := range documents {
		indexes = append(indexes, index+1)
	}
	return m.buildSyntheticSourcesListForIndexes(documents, indexes)
}

func (m *model) buildSyntheticSourcesListForIndexes(documents []search.Document, indexes []int) string {
	if len(documents) == 0 || len(indexes) == 0 {
		return ""
	}

	var builder strings.Builder
	builder.WriteString(m.localizer.Get("section.sources"))
	for _, index := range indexes {
		if index <= 0 || index > len(documents) {
			continue
		}
		document := documents[index-1]
		_, _ = fmt.Fprintf(&builder, "- [%d] %s\n", index, strings.TrimSpace(document.URL))
	}
	return strings.TrimSpace(builder.String())
}

func (m *model) appendSyntheticSourcesIfMissing(raw string, documents []search.Document) string {
	if strings.TrimSpace(raw) == "" || len(documents) == 0 {
		return raw
	}

	_, answer, active := splitThinkingOutput(raw)
	processed := answer
	if active {
		sanitized, valid := sanitizeCitationMarkers(answer, len(documents))
		if sanitized != answer {
			answer = sanitized
			processed = sanitized
		}
		if valid {
			return raw
		}
	} else {
		sanitized, valid := sanitizeCitationMarkers(raw, len(documents))
		if sanitized != raw {
			processed = sanitized
		}
		if valid {
			return raw
		}
	}

	indexes := extractCitationIndexes(processed, len(documents))
	sources := m.buildSyntheticSourcesListForIndexes(documents, indexes)
	if sources == "" {
		sources = m.buildSyntheticSourcesList(documents)
	}
	if sources == "" {
		return raw
	}
	if active {
		prefix := strings.TrimSuffix(raw, answer)
		return strings.TrimRight(prefix+strings.TrimSpace(processed), "\n") + "\n\n" + sources
	}
	return strings.TrimRight(processed, "\n") + "\n\n" + sources
}

func sanitizeCitationMarkers(content string, maxIndex int) (string, bool) {
	if strings.TrimSpace(content) == "" {
		return content, false
	}
	valid := true
	sanitized := numericCitationPattern.ReplaceAllStringFunc(content, func(match string) string {
		groups := numericCitationPattern.FindStringSubmatch(match)
		if len(groups) != 2 {
			valid = false
			return ""
		}
		parts := strings.Split(groups[1], ",")
		kept := make([]string, 0, len(parts))
		for _, part := range parts {
			index, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || index <= 0 || index > maxIndex {
				valid = false
				continue
			}
			kept = append(kept, strconv.Itoa(index))
		}
		if len(kept) == 0 {
			return ""
		}
		return "[" + strings.Join(kept, ", ") + "]"
	})
	return strings.TrimSpace(sanitized), valid && hasCitationMarkers(sanitized)
}

func extractCitationIndexes(content string, maxIndex int) []int {
	matches := numericCitationPattern.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(matches))
	indexes := make([]int, 0, len(matches))
	for _, match := range matches {
		if len(match) != 2 {
			continue
		}
		for _, part := range strings.Split(match[1], ",") {
			index, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || index <= 0 || index > maxIndex {
				continue
			}
			if _, ok := seen[index]; ok {
				continue
			}
			seen[index] = struct{}{}
			indexes = append(indexes, index)
		}
	}
	sort.Ints(indexes)
	return indexes
}

func (m model) requestSystemPrompt(override string, requestModel string) string {
	prompt := strings.TrimSpace(override)
	if prompt == "" {
		prompt = m.cfg.SystemPrompt
	}
	_ = requestModel
	return stripThinkingToken(prompt)
}

func (m model) modeLabel() string {
	switch m.mode {
	case modeReasoning:
		return m.localizer.Get("mode.reasoning")
	case modeChat:
		return m.localizer.Get("mode.chat")
	default:
		return m.localizer.Get("mode.normal")
	}
}

func (m model) chatModelLabel() string {
	if trimmed := strings.TrimSpace(m.chatModel); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(m.cfg.Model)
}

func (m *model) cycleMode() {
	switch m.mode {
	case modeNormal:
		m.mode = modeReasoning
	case modeReasoning:
		m.mode = modeChat
	default:
		m.mode = modeNormal
	}
}

func (m model) buildRequestMessages(prompt string, systemOverride string, requestModel string) []ollama.ChatMessage {
	requestMessages := make([]ollama.ChatMessage, 0, len(m.session)+2)
	requestMessages = append(requestMessages, ollama.ChatMessage{Role: "system", Content: m.requestSystemPrompt(systemOverride, requestModel)})
	if m.mode == modeChat {
		requestMessages = append(requestMessages, m.session...)
	}
	requestMessages = append(requestMessages, ollama.ChatMessage{Role: "user", Content: prompt})
	return requestMessages
}

func countTokenUsage(messages []ollama.ChatMessage) tokenUsage {
	usage := tokenUsage{}
	for _, message := range messages {
		tokens := search.ApproximateTokenCount(message.Content)
		if strings.EqualFold(strings.TrimSpace(message.Role), "system") {
			usage.system += tokens
			continue
		}
		usage.content += tokens
	}
	return usage
}

func formatCompactTokenCount(tokens int) string {
	if tokens < 1000 {
		return strconv.Itoa(tokens)
	}
	value := float64(tokens) / 1000
	formatted := fmt.Sprintf("%.1fk", value)
	formatted = strings.Replace(formatted, ".0k", "k", 1)
	return formatted
}

func formatTokenUsage(usage tokenUsage) string {
	return fmt.Sprintf(
		"Tokens %s [ System %s · Content %s ]",
		formatCompactTokenCount(usage.total()),
		formatCompactTokenCount(usage.system),
		formatCompactTokenCount(usage.content),
	)
}

func slashCommandSuggestions(commands map[string]config.SlashCommand) []string {
	names := make([]string, 0, len(commands)+3)
	seen := make(map[string]struct{}, len(commands)+3)
	for name := range commands {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			continue
		}
		seen[trimmed] = struct{}{}
		names = append(names, "/"+trimmed+" ")
	}
	seen[strings.TrimPrefix(slashCommandHelp, "/")] = struct{}{}
	names = append(names, slashCommandHelp+" ")
	seen[strings.TrimPrefix(slashCommandModels, "/")] = struct{}{}
	names = append(names, slashCommandModels+" ")
	seen[strings.TrimPrefix(slashCommandThemes, "/")] = struct{}{}
	names = append(names, slashCommandThemes+" ")
	sort.Strings(names)

	return names
}

func filterSlashCommands(commands map[string]config.SlashCommand, prefix string) []string {
	all := make([]string, 0, len(commands)+2)
	for name := range commands {
		trimmed := strings.TrimSpace(name)
		if trimmed != "" {
			all = append(all, trimmed)
		}
	}
	all = append(all, strings.TrimPrefix(slashCommandHelp, "/"))
	all = append(all, strings.TrimPrefix(slashCommandModels, "/"))

	var filtered []string
	for _, name := range all {
		if strings.HasPrefix(name, prefix) {
			filtered = append(filtered, name)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	sort.Strings(filtered)
	filtered = slicesCompact(filtered)
	return filtered
}

func slicesCompact(values []string) []string {
	if len(values) <= 1 {
		return values
	}
	out := values[:1]
	for i := 1; i < len(values); i++ {
		if values[i] == values[i-1] {
			continue
		}
		out = append(out, values[i])
	}
	return out
}

func (m *model) updateSlashAutocomplete() {
	input := strings.TrimLeft(m.input.Value(), " \t")

	// Check if we're typing a slash command
	if !strings.HasPrefix(input, "/") {
		m.slashAutocompleteOpen = false
		m.filteredSlashCommands = nil
		m.slashAutocompleteIndex = -1
		m.slashAutocompletePrefix = ""
		return
	}

	// Extract the command prefix (everything after "/" and before space or end)
	parts := strings.Fields(input)
	if len(parts) == 0 {
		m.slashAutocompleteOpen = false
		m.filteredSlashCommands = nil
		m.slashAutocompleteIndex = -1
		m.slashAutocompletePrefix = ""
		return
	}

	commandPart := strings.TrimPrefix(parts[0], "/")

	// If we've completed a command (has whitespace after), hide autocomplete.
	if len(input) > len(parts[0]) && unicode.IsSpace(rune(input[len(parts[0])])) {
		m.slashAutocompleteOpen = false
		m.filteredSlashCommands = nil
		m.slashAutocompleteIndex = -1
		m.slashAutocompletePrefix = ""
		return
	}

	// Filter commands
	filtered := filterSlashCommands(m.cfg.Commands, commandPart)

	if len(filtered) == 0 {
		m.slashAutocompleteOpen = false
		m.filteredSlashCommands = nil
		m.slashAutocompleteIndex = -1
		m.slashAutocompletePrefix = commandPart
		return
	}

	m.slashAutocompleteOpen = true
	m.filteredSlashCommands = filtered
	m.slashAutocompletePrefix = commandPart

	// Reset index if it's out of bounds
	if m.slashAutocompleteIndex < 0 || m.slashAutocompleteIndex >= len(filtered) {
		m.slashAutocompleteIndex = 0
	}
}

func exactSlashCommand(input string, commands map[string]config.SlashCommand) (string, string, bool) {
	if input == "" || !strings.HasPrefix(input, "/") {
		return "", "", false
	}

	slashEnd := strings.IndexFunc(input, unicode.IsSpace)
	if slashEnd == -1 {
		slashEnd = len(input)
	}

	command := input[:slashEnd]
	name := strings.TrimPrefix(command, "/")
	if name == strings.TrimPrefix(slashCommandHelp, "/") {
		return command, input[slashEnd:], true
	}
	if name == strings.TrimPrefix(slashCommandModels, "/") {
		return command, input[slashEnd:], true
	}
	if _, ok := commands[name]; !ok {
		return "", "", false
	}

	return command, input[slashEnd:], true
}

func normalizeRenderedContent(rendered string, trimIndent int) string {
	trimmed := strings.Trim(rendered, "\n")
	if trimmed == "" {
		return ""
	}

	lines := strings.Split(trimmed, "\n")
	if trimIndent <= 0 {
		return trimmed
	}

	for index, line := range lines {
		if strings.TrimSpace(line) == "" {
			lines[index] = ""
			continue
		}
		lines[index] = trimLeadingVisualIndent(line, trimIndent)
	}

	return strings.Join(lines, "\n")
}

func trimLeadingVisualIndent(line string, width int) string {
	prefixEnd := 0
	for prefixEnd < len(line) {
		if line[prefixEnd] != '\x1b' || prefixEnd+1 >= len(line) || line[prefixEnd+1] != '[' {
			break
		}

		sequenceEnd := prefixEnd + 2
		for sequenceEnd < len(line) {
			char := line[sequenceEnd]
			if char >= '@' && char <= '~' {
				sequenceEnd++
				break
			}
			sequenceEnd++
		}
		prefixEnd = sequenceEnd
	}

	prefix := line[:prefixEnd]
	rest := line[prefixEnd:]
	trimmed := 0
	for trimmed < len(rest) && width > 0 {
		switch rest[trimmed] {
		case ' ', '\t':
			trimmed++
			width--
		default:
			return prefix + rest[trimmed:]
		}
	}

	return prefix + rest[trimmed:]
}

func stripANSIBackgroundCodes(value string) string {
	if value == "" {
		return value
	}

	var out strings.Builder
	out.Grow(len(value))

	for index := 0; index < len(value); {
		if !startsCSI(value, index) {
			out.WriteByte(value[index])
			index++
			continue
		}

		seqStart := index
		paramsStart := index + 2
		cmdIndex, ok := findCSICommandEnd(value, paramsStart)
		if !ok {
			out.WriteString(value[seqStart:])
			break
		}

		command := value[cmdIndex]
		params := value[paramsStart:cmdIndex]
		index = cmdIndex + 1

		if command != 'm' {
			out.WriteString(value[seqStart:index])
			continue
		}

		filtered := filterBackgroundSGRParams(params)
		if filtered == "" {
			continue
		}
		out.WriteString("\x1b[")
		out.WriteString(filtered)
		out.WriteByte('m')
	}

	return out.String()
}

func stripANSISequences(value string) string {
	if value == "" {
		return value
	}

	var out strings.Builder
	out.Grow(len(value))

	for index := 0; index < len(value); {
		if !startsCSI(value, index) {
			out.WriteByte(value[index])
			index++
			continue
		}

		cmdIndex, ok := findCSICommandEnd(value, index+2)
		if !ok {
			break
		}
		index = cmdIndex + 1
	}

	return out.String()
}

func startsCSI(value string, index int) bool {
	return index+1 < len(value) && value[index] == '\x1b' && value[index+1] == '['
}

func findCSICommandEnd(value string, start int) (int, bool) {
	for index := start; index < len(value); index++ {
		char := value[index]
		if char >= '@' && char <= '~' {
			return index, true
		}
	}
	return -1, false
}

func filterBackgroundSGRParams(params string) string {
	if params == "" {
		return "0"
	}

	raw := strings.Split(params, ";")
	filtered := make([]string, 0, len(raw))

	for index := 0; index < len(raw); index++ {
		part := raw[index]
		if part == "" {
			continue
		}

		code, err := strconv.Atoi(part)
		if err != nil {
			filtered = append(filtered, part)
			continue
		}

		nextIndex, consumed := consumeExtendedBackground(raw, index, code)
		if consumed {
			index = nextIndex
			continue
		}

		if code == 0 {
			filtered = append(filtered, part)
			continue
		}

		if isBackgroundCode(code) {
			continue
		}

		filtered = append(filtered, part)
	}

	return strings.Join(filtered, ";")
}

func consumeExtendedBackground(raw []string, index, code int) (int, bool) {
	if code != 48 || index+1 >= len(raw) {
		return index, false
	}

	next := raw[index+1]
	if next == "5" && index+2 < len(raw) {
		return index + 2, true
	}
	if next == "2" && index+4 < len(raw) {
		return index + 4, true
	}

	return index, true
}

func isBackgroundCode(code int) bool {
	if code == 49 {
		return true
	}
	if code >= 40 && code <= 47 {
		return true
	}
	return code >= 100 && code <= 107
}

func waitForStream(ch <-chan streamEvent) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-ch
		if !ok || event.done {
			return streamDoneMsg{}
		}
		if event.err != nil {
			return streamErrMsg{err: event.err}
		}
		if event.progress != nil {
			return streamProgressMsg{update: *event.progress}
		}
		if event.preparedPrompt != "" {
			return streamPreparedMsg{
				prompt:     event.preparedPrompt,
				docs:       append([]search.Document(nil), event.preparedDocs...),
				query:      strings.TrimSpace(event.preparedQuery),
				queries:    append([]string(nil), event.searchQueries...),
				cacheQuery: event.cacheQuery,
				cacheDocs:  append([]search.Document(nil), event.cacheDocs...),
			}
		}
		return streamChunkMsg{content: event.chunk}
	}
}

func idleTick() tea.Cmd {
	return tea.Tick(150*time.Millisecond, func(t time.Time) tea.Msg {
		return idleTickMsg(t)
	})
}

func requestTimeoutDuration(seconds int) time.Duration {
	if seconds <= 0 {
		return requestTimeoutFallback
	}
	return time.Duration(seconds) * time.Second
}

type requestStageError struct {
	stage requestStage
	err   error
}

func (e requestStageError) Error() string {
	return e.err.Error()
}

func (e requestStageError) Unwrap() error {
	return e.err
}

func startIdleTimeoutWatcher(ctx context.Context, timeout time.Duration, cancel context.CancelFunc) (func(), func() bool, func()) {
	var timedOut atomic.Bool
	activityCh := make(chan struct{}, 1)
	stopCh := make(chan struct{})
	var stopOnce sync.Once

	touch := func() {
		select {
		case activityCh <- struct{}{}:
		default:
		}
	}

	stop := func() {
		stopOnce.Do(func() {
			close(stopCh)
		})
	}

	go func() {
		timer := time.NewTimer(timeout)
		defer timer.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-activityCh:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(timeout)
			case <-timer.C:
				timedOut.Store(true)
				cancel()
				return
			}
		}
	}()

	touch()
	return touch, timedOut.Load, stop
}

func (m *model) startRequest(prompt string) tea.Cmd {
	if handled, cmd := m.handleBuiltInSlash(prompt); handled {
		return cmd
	}

	expansion, err := slash.Resolve(prompt, m.cfg)
	if err != nil {
		return func() tea.Msg { return streamErrMsg{err: err} }
	}
	m.logSessionEntry("user_input", prompt)

	if expansion.Kind == slash.KindConfig {
		if m.openInEditor == nil {
			m.setStatus(m.localizer.Get("status.editor_failed"))
			return nil
		}
		m.input.Focus()
		m.input.CursorEnd()
		m.setStatus(m.localizer.Get("status.config_opening"))
		return editConfigInExternalEditor(m.localizer, m.cfg.Editor, m.configPath)
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.requesting = true
	m.userCanceled = false
	m.state = stateStreaming
	m.input.Blur()
	m.spinnerVisible = true
	m.lastTokenAt = time.Now().Add(-idleThreshold)
	m.reasoningPulseStep = -1

	resolvedPrompt := expansion.Prompt
	requestModel := strings.TrimSpace(m.chatModel)
	if strings.TrimSpace(expansion.Model) != "" {
		requestModel = strings.TrimSpace(expansion.Model)
	}
	if expansion.Kind == slash.KindSearch {
		m.startSearchModelWarmup()
		m.lastSearchInteractionID = 0
		m.feedbackRating = feedback.VoteNeutral
		m.setStatus(m.localizer.Get("status.preparing_web_search"))
	} else {
		m.startLLMTimer(m.localizer.Get("status.querying_ollama"))
	}

	m.appendBlock("user", prompt)
	m.progressBlockIndex = -1
	if expansion.Kind == slash.KindSearch {
		m.pendingUserInput = ""
	} else {
		m.pendingUserInput = resolvedPrompt
	}
	m.activeBlockIndex = -1

	streamCh := make(chan streamEvent)
	m.streamCh = streamCh

	go m.runRequestStream(ctx, cancel, resolvedPrompt, requestModel, expansion, streamCh)

	return tea.Batch(waitForStream(streamCh), idleTick())
}

func (m *model) handleBuiltInSlash(prompt string) (bool, tea.Cmd) {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return false, nil
	}

	parts := strings.Fields(trimmed)
	if len(parts) == 0 {
		return false, nil
	}

	if strings.EqualFold(parts[0], slashCommandHelp) {
		m.openHelpModal()
		return true, nil
	}

	if strings.EqualFold(parts[0], slashCommandModels) {
		return true, m.openModelsPopup()
	}
	if strings.EqualFold(parts[0], slashCommandThemes) {
		m.openThemesPopup()
		return true, nil
	}

	return false, nil
}

func (m *model) openHelpModal() {
	m.helpModalOpen = true
	m.helpModalScroll = 0
	m.input.SetValue("")
	m.input.Focus()
	m.input.CursorEnd()
}

type modelsLoadedMsg struct {
	models []models.Model
	err    error
}

func (m *model) openModelsPopup() tea.Cmd {
	m.modelsOpen = true
	m.modelsLoading = true
	m.modelsItems = nil
	m.modelsFiltered = nil
	m.modelsIndex = -1
	m.modelsFilter = ""
	m.modelsLoadErr = ""
	m.input.SetValue("")
	m.input.Blur()
	m.setStatus(m.localizer.Get("status.models_loading"))

	provider := m.modelsProvider
	if provider == nil {
		m.modelsLoading = false
		m.modelsLoadErr = m.localizer.Get("status.models_unavailable")
		return nil
	}

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		available, err := provider.ListModels(ctx)
		return modelsLoadedMsg{models: available, err: err}
	}
}

func (m *model) resetModelsPopup() {
	m.modelsOpen = false
	m.modelsLoading = false
	m.modelsItems = nil
	m.modelsFiltered = nil
	m.modelsIndex = -1
	m.modelsFilter = ""
	m.modelsLoadErr = ""
}

func (m *model) closeModelsPopup() {
	m.resetModelsPopup()
	m.input.SetValue("")
	m.input.Focus()
	m.input.CursorEnd()
}

func (m *model) applyModelsFilter() {
	filter := strings.TrimSpace(m.modelsFilter)
	if filter == "" {
		m.modelsFiltered = append([]models.Model(nil), m.modelsItems...)
	} else {
		needle := strings.ToLower(filter)
		m.modelsFiltered = m.modelsFiltered[:0]
		for _, candidate := range m.modelsItems {
			if strings.Contains(strings.ToLower(candidate.Name), needle) ||
				strings.Contains(strings.ToLower(candidate.Provider), needle) ||
				strings.Contains(strings.ToLower(candidate.ProviderLabel), needle) {
				m.modelsFiltered = append(m.modelsFiltered, candidate)
			}
		}
	}
	if m.modelsIndex < 0 || m.modelsIndex >= len(m.modelsFiltered) {
		m.modelsIndex = 0
		if len(m.modelsFiltered) == 0 {
			m.modelsIndex = -1
		}
	}
}

func (m *model) selectCurrentModel() {
	if m.modelsIndex < 0 || m.modelsIndex >= len(m.modelsFiltered) {
		return
	}
	selected := strings.TrimSpace(m.modelsFiltered[m.modelsIndex].Name)
	if selected == "" {
		return
	}
	if provider := strings.TrimSpace(m.modelsFiltered[m.modelsIndex].Provider); provider != "" {
		m.chatModel = provider + "/" + selected
	} else {
		m.chatModel = selected
	}
	m.setStatus(fmt.Sprintf(m.localizer.Get("status.model_selected"), m.chatModel))
	m.resetModelsPopup()
	m.input.SetValue("")
	m.input.Focus()
	m.input.CursorEnd()
}

func (m *model) openThemesPopup() {
	m.themesOpen = true
	m.themesItems = m.themesItems[:0]
	for name := range m.cfg.Themes {
		m.themesItems = append(m.themesItems, name)
	}
	sort.Strings(m.themesItems)
	m.themesFilter = ""
	m.themesIndex = -1
	m.applyThemesFilter()
	m.input.SetValue("")
	m.input.Blur()
	m.setStatus(m.localizer.Get("status.themes_loaded"))
}

func (m *model) closeThemesPopup() {
	m.themesOpen = false
	m.themesItems = nil
	m.themesFiltered = nil
	m.themesIndex = -1
	m.themesFilter = ""
	m.input.SetValue("")
	m.input.Focus()
	m.input.CursorEnd()
}

func (m *model) applyThemesFilter() {
	filter := strings.ToLower(strings.TrimSpace(m.themesFilter))
	m.themesFiltered = m.themesFiltered[:0]
	for _, name := range m.themesItems {
		if filter == "" || strings.Contains(strings.ToLower(name), filter) {
			m.themesFiltered = append(m.themesFiltered, name)
		}
	}
	m.themesIndex = 0
	if len(m.themesFiltered) == 0 {
		m.themesIndex = -1
	}
}

func (m *model) selectCurrentTheme() {
	if m.themesIndex < 0 || m.themesIndex >= len(m.themesFiltered) {
		return
	}
	selected := m.themesFiltered[m.themesIndex]
	m.applyTheme(selected)
	m.closeThemesPopup()
	m.refreshViewport()
	m.refreshSidebar()
	m.setStatus(fmt.Sprintf(m.localizer.Get("status.theme_selected"), selected))
}

func (m *model) startSearchModelWarmup() {
	if m == nil || m.client == nil {
		return
	}

	modelName := strings.TrimSpace(m.chatModel)
	if modelName == "" {
		return
	}

	// Warm models in the background without blocking /search preparation.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), searchWarmupTimeout)
		defer cancel()
		_ = m.client.PreloadModel(ctx, modelName)
	}()
}

func (m *model) runRequestStream(ctx context.Context, cancel context.CancelFunc, resolvedPrompt string, requestModel string, expansion slash.Expansion, streamCh chan<- streamEvent) {
	defer close(streamCh)

	llmTimedOut := func() bool { return false }
	searchTouch := noOpActivity
	searchTimedOut := noTimeoutTriggered
	stopSearchTimeout := noOpActivity
	startSearchTimeout := func() {
		stopSearchTimeout()
		searchTouch, searchTimedOut, stopSearchTimeout = startIdleTimeoutWatcher(ctx, requestTimeoutDuration(m.cfg.SearchTimeout), cancel)
	}
	defer stopSearchTimeout()

	promptForModel, err := m.preparePromptForModel(promptPreparationContext{
		ctx:            ctx,
		resolvedPrompt: resolvedPrompt,
		requestModel:   requestModel,
		expansion:      expansion,
		searchTouch: func() {
			searchTouch()
		},
		searchTimedOut: func() bool {
			return searchTimedOut()
		},
		startSearchTimer: startSearchTimeout,
		setLLMTimedOut: func(timedOut func() bool) {
			if timedOut != nil {
				llmTimedOut = timedOut
			}
		},
		llmTimedOut: func() bool {
			return llmTimedOut()
		},
		stopSearchTimer: stopSearchTimeout,
		streamCh:        streamCh,
	})
	if err != nil {
		return
	}
	stopSearchTimeout()

	requestMessages := m.buildRequestMessages(promptForModel, expansion.SystemPrompt, requestModel)
	requestTokenUsage := countTokenUsage(requestMessages)
	m.logSessionEntry("model_used", requestModel)
	m.logSessionEntry("prompt_sent_to_model", promptForModel)
	systemPrompt := ""
	for _, message := range requestMessages {
		if strings.EqualFold(strings.TrimSpace(message.Role), "system") {
			systemPrompt = message.Content
			break
		}
	}
	m.logSessionEntry("system_prompt_sent_to_model", systemPrompt)
	profilingActive := m.profiler != nil && m.profiler.Enabled()
	var generationSpan profiler.Span
	var generationWriter *profiler.GenerationWriter
	var generated strings.Builder
	if profilingActive {
		commandName := "chat"
		if expansion.Kind == slash.KindSearch {
			commandName = "search"
		}
		generationSpan = m.profiler.StartSpan(commandName, "generation", map[string]any{
			"slash_kind": expansion.Kind,
			"mode":       string(m.mode),
		})
		generationSpan.SetModel(requestModel)
		generationSpan.SetTokens(requestTokenUsage.total(), 0)
		generationWriter = profiler.NewGenerationWriter(nil)
	}
	llmTimedOut, streamStats, err := m.streamLLMWithAdaptiveTimeoutWithStats(ctx, cancel, requestModel, requestMessages, m.mode == modeReasoning, func(chunk string) error {
		if profilingActive {
			_, _ = generationWriter.Write([]byte(chunk))
			generated.WriteString(chunk)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case streamCh <- streamEvent{chunk: chunk}:
			return nil
		}
	})
	if profilingActive && expansion.Kind == slash.KindSearch {
		tokensOut := streamStats.EvalCount
		if tokensOut <= 0 {
			tokensOut = profiler.EstimateTokens(generated.String())
		}
		generationSpan.SetTokens(requestTokenUsage.total(), tokensOut)
		duration := generationWriter.Duration()
		if duration > 0 && tokensOut > 0 {
			generationSpan.SetTPS(float64(tokensOut) / duration.Seconds())
		}
	}
	if profilingActive {
		generationSpan.End()
	}
	if err != nil {
		streamCh <- streamEvent{err: stageRequestErr(requestStageLLM, normalizeRequestErr(err, llmTimedOut))}
		return
	}
	streamCh <- streamEvent{done: true}
}

func (m *model) preparePromptForModel(params promptPreparationContext) (string, error) {
	promptForModel := params.resolvedPrompt
	if params.expansion.Kind != slash.KindSearch {
		return promptForModel, nil
	}

	emitProgress := func(update search.ProgressUpdate) {
		select {
		case <-params.ctx.Done():
		case params.streamCh <- streamEvent{progress: &update}:
		}
	}
	rewriteFailed := false
	resolveSearchQuery := func(ctx context.Context, originalQuery string) (search.SearchPlan, error) {
		emitProgress(search.ProgressUpdate{Key: progressKeyRewrite, Kind: search.ProgressKindStep, Text: m.localizer.Get("progress.rewrite_query"), State: search.ProgressPending})
		searchPlan, rewriteTimedOut, err := m.rewriteSearchPlan(ctx, originalQuery)
		if rewriteTimedOut != nil {
			params.setLLMTimedOut(rewriteTimedOut)
		}
		if err != nil {
			rewriteFailed = true
			return search.SearchPlan{}, err
		}
		emitProgress(search.ProgressUpdate{Key: progressKeyRewrite, Kind: search.ProgressKindStep, Text: m.localizer.Get("progress.rewrite_query"), State: search.ProgressDone})
		return searchPlan, nil
	}
	params.startSearchTimer()
	prepared, err := m.searchBuilder.Prepare(params.ctx, params.resolvedPrompt, "", resolveSearchQuery, params.searchTouch, emitProgress)
	if err != nil {
		stage := requestStageSearch
		timedOut := params.searchTimedOut
		if rewriteFailed {
			stage = requestStageLLM
			timedOut = params.llmTimedOut
		}
		params.streamCh <- streamEvent{err: stageRequestErr(stage, normalizeRequestErr(err, timedOut))}
		return "", err
	}
	requestTokenUsage := countTokenUsage(m.buildRequestMessages(prepared.Prompt, params.expansion.SystemPrompt, params.requestModel))
	emitProgress(search.ProgressUpdate{Key: progressKeyTokenUsage, Kind: search.ProgressKindStep, Text: formatTokenUsage(requestTokenUsage), State: search.ProgressInfo})
	promptForModel = prepared.Prompt
	if requestTokenUsage.total() > search.MaxPromptTokens {
		emitProgress(search.ProgressUpdate{Key: progressKeyReduction, Kind: search.ProgressKindStep, Text: fmt.Sprintf(m.localizer.Get("progress.context_exceeds"), search.MaxPromptTokens), State: search.ProgressPending})
		params.stopSearchTimer()
		reducedPrompt, reductionTimedOut, reduceErr := m.reduceSearchPrompt(params.ctx, params.requestModel, prepared, emitProgress)
		params.setLLMTimedOut(reductionTimedOut)
		if reduceErr != nil {
			params.streamCh <- streamEvent{err: stageRequestErr(requestStageLLM, normalizeRequestErr(reduceErr, params.llmTimedOut))}
			return "", reduceErr
		}
		promptForModel = reducedPrompt
		reducedTokenUsage := countTokenUsage(m.buildRequestMessages(reducedPrompt, params.expansion.SystemPrompt, params.requestModel))
		emitProgress(search.ProgressUpdate{Key: progressKeyTokenFinal, Kind: search.ProgressKindStep, Text: formatTokenUsage(reducedTokenUsage), State: search.ProgressInfo})
		emitProgress(search.ProgressUpdate{Key: progressKeyReduction, Kind: search.ProgressKindStep, Text: m.localizer.Get("progress.summaries_ready"), State: search.ProgressDone})
	}

	params.searchTouch()
	select {
	case <-params.ctx.Done():
		stage := requestStageSearch
		timedOut := params.searchTimedOut
		if params.llmTimedOut() {
			stage = requestStageLLM
			timedOut = params.llmTimedOut
		}
		params.streamCh <- streamEvent{err: stageRequestErr(stage, normalizeRequestErr(params.ctx.Err(), timedOut))}
		return "", params.ctx.Err()
	case params.streamCh <- streamEvent{
		preparedPrompt: promptForModel,
		preparedDocs:   append([]search.Document(nil), prepared.Documents...),
		preparedQuery:  strings.TrimSpace(prepared.Query),
		searchQueries:  append([]string(nil), prepared.SearchQueries...),
		cacheQuery:     prepared.CacheQuery,
		cacheDocs:      append([]search.Document(nil), prepared.CacheDocs...),
	}:
	}

	return promptForModel, nil
}

func waitForBackgroundMsg(channel <-chan tea.Msg) tea.Cmd {
	if channel == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-channel
		if !ok {
			return nil
		}
		return msg
	}
}

func (m *model) resetSourceSearch() {
	m.sourceSearchModalOpen = false
	m.sourceSearchInput.SetValue("")
	m.sourceSearchInput.Blur()
	m.sourceSearchQuery = ""
	m.sourceSearchMatches = nil
	m.sourceSearchCurrent = -1
	m.sourceSearchLineOffsets = nil
}

func (m *model) openSourceSearchModal() {
	m.sourceSearchModalOpen = true
	m.sourceSearchInput.SetValue(m.sourceSearchQuery)
	m.sourceSearchInput.Focus()
	m.sourceSearchInput.CursorEnd()
}

func (m *model) closeSourceSearchModal() {
	m.sourceSearchModalOpen = false
	m.sourceSearchInput.Blur()
	m.input.Focus()
	m.input.CursorEnd()
}

func (m *model) executeSourceSearch(query string) {
	if m.state != stateSourceView || m.sourceDocument == nil {
		return
	}

	trimmed := strings.TrimSpace(query)
	m.sourceSearchQuery = trimmed
	m.sourceSearchMatches = nil
	m.sourceSearchCurrent = -1
	m.sourceSearchLineOffsets = nil

	if trimmed == "" {
		m.refreshViewport()
		m.setStatus(m.localizer.Get("status.source_search_empty"))
		return
	}

	m.sourceSearchMatches = findSourceSearchMatches(m.sourceDocument.Markdown, trimmed)
	if len(m.sourceSearchMatches) == 0 {
		m.refreshViewport()
		m.setStatus(fmt.Sprintf(m.localizer.Get("status.source_search_results"), 0))
		return
	}

	m.sourceSearchCurrent = 0
	m.refreshViewport()
	m.gotoSourceSearchMatch(0)
	m.setStatus(fmt.Sprintf(m.localizer.Get("status.source_search_results"), len(m.sourceSearchMatches)))
}

func (m *model) cycleSourceSearch(delta int) {
	if m.state != stateSourceView || len(m.sourceSearchMatches) == 0 {
		return
	}

	current := m.sourceSearchCurrent
	if current < 0 || current >= len(m.sourceSearchMatches) {
		current = 0
	}
	next := (current + delta) % len(m.sourceSearchMatches)
	if next < 0 {
		next += len(m.sourceSearchMatches)
	}
	m.sourceSearchCurrent = next
	m.refreshViewport()
	m.gotoSourceSearchMatch(next)
}

func (m *model) gotoSourceSearchMatch(index int) {
	if index < 0 || index >= len(m.sourceSearchMatches) {
		return
	}

	if index < len(m.sourceSearchLineOffsets) {
		target := m.sourceSearchLineOffsets[index]
		if target < 0 {
			target = 0
		}
		if m.viewport.Height > 0 {
			target -= m.viewport.Height / 2
			if target < 0 {
				target = 0
			}
		}
		m.viewport.SetYOffset(target)
		return
	}

	target := m.sourceSearchMatches[index].line
	if target < 0 {
		target = 0
	}
	if m.viewport.Height > 0 {
		target -= m.viewport.Height / 2
		if target < 0 {
			target = 0
		}
	}
	m.viewport.SetYOffset(target)
}

func findSourceSearchMatches(content, query string) []sourceSearchMatch {
	lowerContent := strings.ToLower(content)
	lowerQuery := strings.ToLower(query)
	if lowerContent == "" || lowerQuery == "" {
		return nil
	}

	matches := make([]sourceSearchMatch, 0)
	searchOffset := 0
	for {
		relative := strings.Index(lowerContent[searchOffset:], lowerQuery)
		if relative < 0 {
			break
		}
		start := searchOffset + relative
		end := start + len(lowerQuery)
		line := strings.Count(content[:start], "\n")
		matches = append(matches, sourceSearchMatch{start: start, end: end, line: line})
		searchOffset = end
	}

	return matches
}

func (m *model) renderSourceDocumentContent() string {
	if m.sourceDocument == nil {
		return ""
	}

	content := m.sourceDocument.Markdown
	if m.sourceSearchQuery == "" || len(m.sourceSearchMatches) == 0 {
		m.sourceSearchLineOffsets = nil
		return m.renderMarkdownContent(content)
	}

	rendered := m.renderMarkdownContent(content)
	highlighted, lineOffsets := m.applySourceSearchHighlights(rendered)
	m.sourceSearchLineOffsets = lineOffsets
	return highlighted
}

func (m *model) applySourceSearchHighlights(rendered string) (string, []int) {
	if rendered == "" {
		return rendered, nil
	}

	plain := stripANSISequences(rendered)

	allMatchPrefix := "\x1b[38;2;24;24;24;48;2;160;231;252m"
	currentMatchPrefix := "\x1b[38;2;228;238;245;48;2;10;98;200m"
	highlightSuffix := "\x1b[0m"

	lineOffsets := make([]int, len(m.sourceSearchMatches))
	for index := range lineOffsets {
		lineOffsets[index] = -1
	}

	lowerPlain := strings.ToLower(plain)
	lowerQuery := strings.ToLower(m.sourceSearchQuery)
	if lowerQuery == "" {
		return plain, lineOffsets
	}

	type plainMatch struct {
		index int
		start int
		end   int
	}

	renderedMatches := make([]plainMatch, 0, len(m.sourceSearchMatches))
	searchOffset := 0
	for index := range m.sourceSearchMatches {
		relative := strings.Index(lowerPlain[searchOffset:], lowerQuery)
		if relative < 0 {
			break
		}
		start := searchOffset + relative
		end := start + len(lowerQuery)
		if start < 0 || end > len(plain) {
			break
		}
		lineOffsets[index] = strings.Count(plain[:start], "\n")
		renderedMatches = append(renderedMatches, plainMatch{
			index: index,
			start: start,
			end:   end,
		})
		searchOffset = end
	}

	styled := plain
	for index := len(renderedMatches) - 1; index >= 0; index-- {
		match := renderedMatches[index]
		if match.start < 0 || match.end > len(styled) || match.start >= match.end {
			continue
		}
		matchedText := styled[match.start:match.end]
		highlight := allMatchPrefix + matchedText + highlightSuffix
		if match.index == m.sourceSearchCurrent {
			highlight = currentMatchPrefix + matchedText + highlightSuffix
		}
		styled = styled[:match.start] + highlight + styled[match.end:]
	}

	return m.renderAssistantWithBaseBackground(styled), lineOffsets
}

func (m model) sourceSelectionAvailable() bool {
	return len(m.lastSearchDocs) > 0
}

func (m model) inSourceMode() bool {
	return m.state == stateSourceSelect || m.state == stateSourceLoading || m.state == stateSourceView
}

func (m *model) openSourceSelection() tea.Cmd {
	if m.requesting || m.sourceBusy {
		return nil
	}
	if !m.sourceSelectionAvailable() {
		m.setStatus(m.localizer.Get("status.no_sources"))
		return nil
	}
	if !m.inSourceMode() {
		m.sourcePreviousState = m.state
	}
	m.state = stateSourceSelect
	m.sourceMode = sourceModeSelecting
	m.sourceSelectionIndex = 0
	m.sourceDocument = nil
	m.resetSourceSearch()
	m.sidebarTurns = nil
	m.syncPaneLayout()
	m.refreshViewport()
	m.refreshSidebar()
	m.setStatus(m.localizer.Get("status.source_mode_active"))
	return nil
}

func (m *model) closeSourceMode() tea.Cmd {
	if m.sourceCancel != nil {
		m.sourceCancel()
		m.sourceCancel = nil
	}
	m.sourceBusy = false
	m.sourceMode = sourceModeIdle
	m.sourceSelectionIndex = 0
	m.sourceDocument = nil
	m.resetSourceSearch()
	m.sidebarTurns = nil
	if m.sourcePreviousState == "" {
		m.sourcePreviousState = stateComplete
	}
	m.state = m.sourcePreviousState
	m.input.Focus()
	m.input.CursorEnd()
	m.syncPaneLayout()
	m.refreshViewport()
	m.refreshSidebar()
	if m.state == stateReady {
		m.setStatus(m.localizer.Get("status.ready"))
	} else {
		m.setStatus(m.localizer.Get("status.post_request"))
	}
	return nil
}

func (m *model) openSourceByIndex(index int) tea.Cmd {
	if index < 0 || index >= len(m.lastSearchDocs) {
		m.setStatus(m.localizer.Get("status.source_not_found"))
		return nil
	}
	doc := m.lastSearchDocs[index]
	ctx, cancel := context.WithCancel(context.Background())
	m.sourceCancel = cancel
	m.sourceBusy = true
	m.state = stateSourceLoading
	m.sourceMode = sourceModeViewing
	m.sourceSelectionIndex = index + 1
	m.sourceDocument = nil
	m.resetSourceSearch()
	m.sidebarTurns = nil
	m.spinnerVisible = true
	m.input.Blur()
	m.syncPaneLayout()
	m.refreshViewport()
	m.refreshSidebar()
	m.setStatus(m.localizer.Get("status.downloading_source"))
	return func() tea.Msg {
		loaded, err := m.searchBuilder.FetchSource(ctx, doc.URL, doc.Title, nil, nil)
		if err != nil {
			return sourceLoadErrMsg{err: err}
		}
		return sourceLoadedMsg{document: loaded, index: index + 1}
	}
}

func (m *model) startSourceQuestion(prompt string) tea.Cmd {
	if m.sourceBusy || m.sourceDocument == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.sourceCancel = cancel
	m.sourceBusy = true
	m.spinnerVisible = true
	m.sidebarTurns = append(m.sidebarTurns, sourceSidebarTurn{role: "user", content: prompt})
	m.refreshSidebar()
	m.input.Blur()
	m.setStatus(m.localizer.Get("status.llm_on_source"))
	source := *m.sourceDocument
	requestModel := strings.TrimSpace(m.chatModel)
	return func() tea.Msg {
		answer, _, err := m.collectLLMResponse(ctx, requestModel, []ollama.ChatMessage{{Role: "user", Content: m.buildSourceQuestionPrompt(source, prompt)}})
		if err != nil {
			return sourceAnswerErrMsg{err: err}
		}
		return sourceAnswerMsg{question: prompt, answer: answer}
	}
}

func (m *model) buildSourceQuestionPrompt(source search.SourceDocument, prompt string) string {
	var builder strings.Builder
	builder.WriteString(m.localizer.Get("prompt.source_only_answer"))
	builder.WriteString("\n\n")
	builder.WriteString(m.localizer.Get("prompt.source_label"))
	builder.WriteString(": ")
	builder.WriteString(strings.TrimSpace(source.Document.URL))
	builder.WriteString("\n")
	if title := strings.TrimSpace(source.Document.Title); title != "" {
		builder.WriteString(m.localizer.Get("prompt.source_title_label"))
		builder.WriteString(": ")
		builder.WriteString(title)
		builder.WriteString("\n")
	}
	builder.WriteString("\n")
	builder.WriteString(m.localizer.Get("prompt.source_markdown_label"))
	builder.WriteString(":\n")
	builder.WriteString(strings.TrimSpace(source.Markdown))
	builder.WriteString("\n\n")
	builder.WriteString(m.localizer.Get("prompt.user_question_label"))
	builder.WriteString(": ")
	builder.WriteString(strings.TrimSpace(prompt))
	builder.WriteString("\n\n")
	builder.WriteString(m.localizer.Get("prompt.answer_same_language"))
	return builder.String()
}

func (m *model) rewriteSearchPlan(ctx context.Context, originalQuery string) (search.SearchPlan, func() bool, error) {
	examples := make([]search.RewriteExample, 0, 3)
	if m.feedbackStore != nil {
		loaded, err := m.feedbackStore.PositiveExamples(ctx, originalQuery, 3)
		if err == nil {
			examples = make([]search.RewriteExample, 0, len(loaded))
			for _, current := range loaded {
				examples = append(examples, search.RewriteExample{
					OriginalQuery: current.OriginalQuery,
					Queries:       append([]string(nil), current.Queries...),
				})
			}
		}
	}
	messages := []ollama.ChatMessage{{Role: "system", Content: search.BuildSearchRewritePromptWithExamples(originalQuery, examples)}}

	rewriteModel := m.searchQueryModel()
	rewriteSpan := m.profiler.StartSpan("search", "rewrite_query", map[string]any{
		"query_length": len(originalQuery),
	})
	rewriteSpan.SetModel(rewriteModel)

	response, timedOut, streamStats, err := m.collectLLMResponseWithStats(ctx, rewriteModel, messages)
	if err != nil {
		rewriteSpan.End()
		return search.SearchPlan{}, timedOut, err
	}

	if streamStats.EvalCount > 0 {
		rewriteSpan.SetTokens(streamStats.PromptEvalCount, streamStats.EvalCount)
	} else {
		rewriteSpan.SetTokens(profiler.EstimateTokens(search.BuildSearchRewritePromptWithExamples(originalQuery, examples)), profiler.EstimateTokens(response))
	}
	rewriteSpan.End()
	queries := search.ExtractSearchQueries(response)
	if len(queries) == 0 {
		queries = []string{strings.TrimSpace(originalQuery)}
	}
	return search.SearchPlan{
		OriginalQuery: strings.TrimSpace(originalQuery),
		PrimaryQuery:  queries[0],
		Variants:      queries,
		Intent:        search.SearchIntentUnknown,
	}, timedOut, nil
}

func (m *model) searchQueryModel() string {
	return strings.TrimSpace(m.cfg.SearchQueryModel)
}

func (m *model) reduceSearchPrompt(ctx context.Context, requestModel string, prepared search.PreparedPrompt, emitProgress func(search.ProgressUpdate)) (string, func() bool, error) {
	summaries := make([]search.SourceSummary, 0, len(prepared.Documents))
	llmTimedOut := func() bool { return false }
	for index, document := range prepared.Documents {
		progressKey := fmt.Sprintf("%s%d", progressKeyLLMSource, index+1)
		emitProgress(search.ProgressUpdate{
			Key:   progressKey,
			Kind:  search.ProgressKindLLM,
			Text:  fmt.Sprintf(m.localizer.Get("progress.summarizing_source"), index+1, len(prepared.Documents), document.URL),
			State: search.ProgressPending,
		})
		summary, timedOut, err := m.collectLLMResponse(ctx, requestModel, []ollama.ChatMessage{{Role: "user", Content: prepared.BuildDocumentPrompt(document)}})
		if timedOut != nil {
			llmTimedOut = timedOut
		}
		if err != nil {
			return "", llmTimedOut, err
		}
		summaries = append(summaries, search.SourceSummary{
			Title:   document.Title,
			URL:     document.URL,
			Summary: summary,
		})
		emitProgress(search.ProgressUpdate{
			Key:   progressKey,
			Kind:  search.ProgressKindLLM,
			Text:  fmt.Sprintf(m.localizer.Get("progress.source_summarized"), index+1, len(prepared.Documents), document.URL),
			State: search.ProgressDone,
		})
	}

	finalPrompt := prepared.BuildFinalPrompt(summaries)
	return finalPrompt, llmTimedOut, nil
}

func (m *model) collectLLMResponse(ctx context.Context, requestModel string, messages []ollama.ChatMessage) (string, func() bool, error) {
	response, timedOut, _, err := m.collectLLMResponseWithStats(ctx, requestModel, messages)
	return response, timedOut, err
}

func (m *model) collectLLMResponseWithStats(ctx context.Context, requestModel string, messages []ollama.ChatMessage) (string, func() bool, ollama.StreamStats, error) {
	var builder strings.Builder
	timedOut, stats, err := m.streamLLMWithAdaptiveTimeoutWithStats(ctx, nil, requestModel, messages, false, func(chunk string) error {
		builder.WriteString(chunk)
		return nil
	})
	if err != nil {
		return "", timedOut, stats, err
	}
	return strings.TrimSpace(builder.String()), timedOut, stats, nil
}

func (m *model) streamLLMWithAdaptiveTimeout(ctx context.Context, cancel context.CancelFunc, requestModel string, messages []ollama.ChatMessage, thinking bool, onChunk func(string) error) (func() bool, error) {
	timedOut, _, err := m.streamLLMWithAdaptiveTimeoutWithStats(ctx, cancel, requestModel, messages, thinking, onChunk)
	return timedOut, err
}

func (m *model) streamLLMWithAdaptiveTimeoutWithStats(ctx context.Context, cancel context.CancelFunc, requestModel string, messages []ollama.ChatMessage, thinking bool, onChunk func(string) error) (func() bool, ollama.StreamStats, error) {
	if cancel == nil {
		var innerCancel context.CancelFunc
		ctx, innerCancel = context.WithCancel(ctx)
		defer innerCancel()
		cancel = innerCancel
	}

	currentTouch, currentTimedOut, stopCurrent := startIdleTimeoutWatcher(ctx, requestTimeoutDuration(m.cfg.LLMResolveTimeout), cancel)
	defer func() {
		if stopCurrent != nil {
			stopCurrent()
		}
	}()

	firstChunk := true
	stats, err := m.client.StreamChatWithModelWithThinkingStats(ctx, requestModel, messages, thinking, func(chunk string) error {
		if firstChunk {
			if stopCurrent != nil {
				stopCurrent()
			}
			currentTouch, currentTimedOut, stopCurrent = startIdleTimeoutWatcher(ctx, requestTimeoutDuration(m.cfg.LLMTimeout), cancel)
			firstChunk = false
		}
		currentTouch()
		return onChunk(chunk)
	})

	return currentTimedOut, stats, err
}

func normalizeRequestErr(err error, timedOut func() bool) error {
	if err == nil {
		return nil
	}
	if timedOut != nil && timedOut() && errors.Is(err, context.Canceled) {
		return context.DeadlineExceeded
	}
	return err
}

func stageRequestErr(stage requestStage, err error) error {
	if err == nil {
		return nil
	}
	var stageErr requestStageError
	if errors.As(err, &stageErr) {
		return err
	}
	return requestStageError{stage: stage, err: err}
}
