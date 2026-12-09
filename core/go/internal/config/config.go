// Package config loads and validates the Core configuration (ADR-0002).
// Config holds paths to secrets, never secret values.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zone database embedded: the container has none

	"gopkg.in/yaml.v3"
)

var identRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// Tiers are the logical model tiers (Blueprint §8.5).
var Tiers = []string{"fast", "standard", "deep"}

type TaskBudget struct {
	MaxCostUSD     float64 `yaml:"max_cost_usd" json:"max_cost_usd"`
	MaxIterations  int     `yaml:"max_iterations" json:"max_iterations"`
	MaxWallSeconds int     `yaml:"max_wall_seconds" json:"max_wall_seconds"`
}

// ModelRoute is one OpenRouter route for a tier. Display name, provider API
// model ID and route ID are distinct values (Blueprint §13 model identity).
type ModelRoute struct {
	// Provider is "openrouter" (default) or the id of an openai_compatible provider.
	Provider        string  `yaml:"provider" json:"provider"`
	DisplayName     string  `yaml:"display_name" json:"display_name"`
	APIModelID      string  `yaml:"api_model_id" json:"api_model_id"`
	RouteID         string  `yaml:"route_id" json:"route_id"`
	ReasoningEffort string  `yaml:"reasoning_effort" json:"reasoning_effort"`
	PriceInPerMTok  float64 `yaml:"price_in_per_mtok" json:"price_in_per_mtok"`
	PriceOutPerMTok float64 `yaml:"price_out_per_mtok" json:"price_out_per_mtok"`
	MaxOutputTokens int     `yaml:"max_output_tokens" json:"max_output_tokens"`
	// Free marks a zero-price route. Only then may prices be 0; otherwise an
	// unknown price fails closed.
	Free bool `yaml:"free" json:"free"`
	// StructuredOutput is "native" (provider JSON-schema response format, the
	// default) or "prompt" (schema in the prompt; still validated in Core).
	StructuredOutput string `yaml:"structured_output" json:"structured_output"`
	// PromptLogging is "none" (default) or "may_log" when the endpoint may store
	// or train on prompts. may_log routes only serve tasks marked public.
	PromptLogging string `yaml:"prompt_logging" json:"prompt_logging"`
}

// MayLog reports whether the route may log prompts.
func (r ModelRoute) MayLog() bool { return r.PromptLogging == "may_log" }

type Config struct {
	ConfigVersion int `yaml:"config_version" json:"config_version"`
	// Timezone is the workspace time zone (Blueprint OL-08): every "today",
	// schedule and deadline uses it, never UTC by accident.
	Timezone string `yaml:"timezone" json:"timezone"`
	// HomeCity is the owner's place for weather, prayer times and routes when a request names none (ADR-0063).
	HomeCity string `yaml:"home_city" json:"home_city"`
	// PromptBudgetChars is the per-tier prompt budget (Blueprint OL-05): the
	// worker trims untrusted observations to fit; calls still over it are flagged.
	PromptBudgetChars map[string]int `yaml:"prompt_budget_chars" json:"prompt_budget_chars"`
	Server            struct {
		Bind      string `yaml:"bind" json:"bind"`
		TokenFile string `yaml:"token_file" json:"token_file"`
		RatePerS  int    `yaml:"rate_per_second" json:"rate_per_second"`
		// DenyCIDRs: connections from these networks are closed before any
		// request is read (the browser network must never reach the API).
		DenyCIDRs []string `yaml:"deny_cidrs" json:"deny_cidrs"`
	} `yaml:"server" json:"server"`
	Database struct {
		Path      string `yaml:"path" json:"path"`
		BackupDir string `yaml:"backup_dir" json:"backup_dir"`
	} `yaml:"database" json:"database"`
	Workspace struct {
		Root string `yaml:"root" json:"root"`
	} `yaml:"workspace" json:"workspace"`
	Worker struct {
		Command            []string `yaml:"command" json:"command"`
		IdleTimeoutSeconds int      `yaml:"idle_timeout_seconds" json:"idle_timeout_seconds"`
		MaxWorkers         int      `yaml:"max_workers" json:"max_workers"`
		MaxConcurrentTasks int      `yaml:"max_concurrent_tasks" json:"max_concurrent_tasks"`
		ScratchRoot        string   `yaml:"scratch_root" json:"scratch_root"`
		CallTimeoutSeconds int      `yaml:"call_timeout_seconds" json:"call_timeout_seconds"`
	} `yaml:"worker" json:"worker"`
	Budgets struct {
		TaskDefault TaskBudget `yaml:"task_default" json:"task_default"`
		Global      struct {
			DailyCostUSD float64 `yaml:"daily_cost_usd" json:"daily_cost_usd"`
		} `yaml:"global" json:"global"`
	} `yaml:"budgets" json:"budgets"`
	Providers struct {
		OpenRouter struct {
			BaseURL        string `yaml:"base_url" json:"base_url"`
			KeyFile        string `yaml:"key_file" json:"key_file"`
			TimeoutSeconds int    `yaml:"timeout_seconds" json:"timeout_seconds"`
		} `yaml:"openrouter" json:"openrouter"`
		// OpenAICompatible are additional providers (ADR-0021), e.g. a second
		// vendor's OpenAI-compatible endpoint, used as fallback routes.
		OpenAICompatible []struct {
			ID             string `yaml:"id" json:"id"`
			BaseURL        string `yaml:"base_url" json:"base_url"`
			KeyFile        string `yaml:"key_file" json:"key_file"`
			TimeoutSeconds int    `yaml:"timeout_seconds" json:"timeout_seconds"`
		} `yaml:"openai_compatible" json:"openai_compatible"`
	} `yaml:"providers" json:"providers"`
	Models map[string][]ModelRoute `yaml:"models" json:"models"`
	// Routing tunes adaptive routing (ADR-0054). Tier rescue is on by default.
	Routing struct {
		NoTierRescue bool `yaml:"no_tier_rescue" json:"no_tier_rescue"`
		// FreePatienceSeconds: how long a free route may take before the call moves on, per tier.
		// Default fast 20, standard 45, deep 90; a negative value removes the limit for that tier.
		FreePatienceSeconds map[string]int `yaml:"free_patience_seconds" json:"free_patience_seconds"`
	} `yaml:"routing" json:"routing"`
	// Reply: every owner task ends with a reply and an adaptive view (ADR-0055).
	Reply struct {
		Disabled bool `yaml:"disabled" json:"disabled"`
	} `yaml:"reply" json:"reply"`
	Tools struct {
		WebFetch struct {
			AllowDomains   []string `yaml:"allow_domains" json:"allow_domains"`
			MaxBytes       int64    `yaml:"max_bytes" json:"max_bytes"`
			TimeoutSeconds int      `yaml:"timeout_seconds" json:"timeout_seconds"`
			// FollowResults lets a task read pages the Core found for it (search and news results, links of fetched
			// pages) outside allow_domains (ADR-0062).
			FollowResults bool `yaml:"follow_results" json:"follow_results"`
		} `yaml:"web.fetch" json:"web.fetch"`
		WebSearch struct {
			Provider      string `yaml:"provider" json:"provider"` // chromium | searxng | wikipedia | brave | none
			WikipediaLang string `yaml:"wikipedia_lang" json:"wikipedia_lang"`
			// Chromium (ADR-0062): result pages of these engines, read in the isolated browser, in order.
			Engines      []string `yaml:"engines" json:"engines"`
			BraveKeyFile string   `yaml:"brave_key_file" json:"brave_key_file"`
			// SearXNG (ADR-0087): a self-hosted metasearch instance. With provider searxng it is the only searcher; with provider
			// chromium it is tried first and the scraping engines become the fallback.
			SearxngURL     string   `yaml:"searxng_url" json:"searxng_url"`
			SearxngEngines []string `yaml:"searxng_engines" json:"searxng_engines"`
			MaxResults     int      `yaml:"max_results" json:"max_results"`
		} `yaml:"web.search" json:"web.search"`
	} `yaml:"tools" json:"tools"`
	Approvals struct {
		TTLSeconds int `yaml:"ttl_seconds" json:"ttl_seconds"`
	} `yaml:"approvals" json:"approvals"`
	// Inputs is the timeout policy for unanswered clarification questions (Blueprint §8.2).
	Inputs struct {
		RemindAfterSeconds int    `yaml:"remind_after_seconds" json:"remind_after_seconds"` // 0 = no reminder
		TimeoutSeconds     int    `yaml:"timeout_seconds" json:"timeout_seconds"`
		OnTimeout          string `yaml:"on_timeout" json:"on_timeout"` // fail | continue (with stated assumptions)
	} `yaml:"inputs" json:"inputs"`
	Webhooks []Webhook `yaml:"webhooks" json:"webhooks"`
	// Release pins the signed runtime (ADR-0037): with a public key set, the Core
	// verifies the image's release manifest before it starts.
	Release struct {
		PublicKey string `yaml:"public_key" json:"public_key"` // base64 Ed25519; not secret
		Manifest  string `yaml:"manifest" json:"manifest"`
		Required  bool   `yaml:"required" json:"required"` // refuse to start when verification fails
	} `yaml:"release" json:"release"`
	// Web configures the Workspace Web App (ADR-0041).
	Web struct {
		Enabled bool   `yaml:"enabled" json:"enabled"`
		Origin  string `yaml:"origin" json:"origin"` // e.g. https://aura.example.com — the only host where session cookies count
		// APIHosts are hosts that serve the bearer-token API only (no cookies), e.g. a separate API subdomain.
		APIHosts     []string `yaml:"api_hosts" json:"api_hosts"`
		SessionHours int      `yaml:"session_hours" json:"session_hours"`
		// TrustedProxyCIDRs: requests from these addresses (the tunnel connector) carry the client IP in CF-Connecting-IP.
		TrustedProxyCIDRs []string `yaml:"trusted_proxy_cidrs" json:"trusted_proxy_cidrs"`
	} `yaml:"web" json:"web"`
	// Specialists are subagent profiles (ADR-0046).
	Specialists []SpecialistProfile `yaml:"specialists" json:"specialists"`
	// Connectors are integration pilots (ADR-0045).
	Connectors struct {
		GitHub struct {
			Enabled  bool     `yaml:"enabled" json:"enabled"`
			TokenRef string   `yaml:"token_ref" json:"token_ref"` // vault:connector.github (fine-grained, read-only)
			Repos    []string `yaml:"repos" json:"repos"`         // owner/name allowlist checked by the Core
		} `yaml:"github" json:"github"`
	} `yaml:"connectors" json:"connectors"`
	// Channels are messaging channels to the owner (ADR-0044).
	Channels struct {
		Telegram struct {
			Enabled        bool     `yaml:"enabled" json:"enabled"`
			TokenRef       string   `yaml:"token_ref" json:"token_ref"` // vault:connector.telegram
			AllowedUserIDs []int64  `yaml:"allowed_user_ids" json:"allowed_user_ids"`
			DefaultTools   []string `yaml:"default_tools" json:"default_tools"`
			DefaultDomains []string `yaml:"default_domains" json:"default_domains"`
		} `yaml:"telegram" json:"telegram"`
	} `yaml:"channels" json:"channels"`
	// Browser configures browser automation v1 (ADR-0039): the isolated browser
	// host's socket and the Core's egress proxy (the browser's only way out).
	Browser struct {
		Socket      string `yaml:"socket" json:"socket"`             // "" disables browser tools
		ProxyListen string `yaml:"proxy_listen" json:"proxy_listen"` // e.g. ":7480" on the internal browser network
		// Downloads go to quarantine and enter the workspace only if their type and size pass.
		Downloads      bool     `yaml:"downloads" json:"downloads"`
		MaxDownloadMB  int      `yaml:"max_download_mb" json:"max_download_mb"`
		DownloadTypes  []string `yaml:"download_types" json:"download_types"`   // allowed file extensions
		UploadsEnabled bool     `yaml:"uploads_enabled" json:"uploads_enabled"` // off by default (Blueprint 8.8.1)
		// Logins are owner-defined credential profiles (ADR-0040): the Core types
		// them; the model only picks the fields. Every login needs an approval.
		Logins []LoginProfile `yaml:"logins" json:"logins"`
	} `yaml:"browser" json:"browser"`
	// Shell configures AURA's server commands (ADR-0065): the shell host's socket in the aura-shell sandbox.
	Shell struct {
		Socket         string `yaml:"socket" json:"socket"`                   // "" disables shell.run
		TimeoutSeconds int    `yaml:"timeout_seconds" json:"timeout_seconds"` // default per command (max 600)
	} `yaml:"shell" json:"shell"`
	// L2 configures AURA-built tools in the WASM sandbox (ADR-0038).
	L2 struct {
		PythonWASM string `yaml:"python_wasm" json:"python_wasm"` // pinned CPython WASI module; "" disables L2
		CacheDir   string `yaml:"cache_dir" json:"cache_dir"`     // compiled-code cache
	} `yaml:"l2" json:"l2"`
	// Secrets configures the encrypted secret store (ADR-0036). Any *_file secret
	// setting may then be "vault:<name>" instead of a file path.
	Secrets struct {
		MasterKeyFile   string `yaml:"master_key_file" json:"master_key_file"`
		PreviousKeyFile string `yaml:"previous_key_file" json:"previous_key_file"` // only during a key rotation
	} `yaml:"secrets" json:"secrets"`
	MCP struct {
		Servers []MCPServer `yaml:"servers" json:"servers"`
	} `yaml:"mcp" json:"mcp"`
	// Improvement configures the closed self-improvement loop (Blueprint §8A.5).
	Improvement struct {
		Enabled             bool    `yaml:"enabled" json:"enabled"`
		MinClassRuns        int     `yaml:"min_class_runs" json:"min_class_runs"`
		SuccessRateTarget   float64 `yaml:"success_rate_target" json:"success_rate_target"`
		MinRepeatedFailures int     `yaml:"min_repeated_failures" json:"min_repeated_failures"`
		LookbackDays        int     `yaml:"lookback_days" json:"lookback_days"`
		RetestRuns          int     `yaml:"retest_runs" json:"retest_runs"`
		NoiseMargin         float64 `yaml:"noise_margin" json:"noise_margin"`
		DailyCostUSD        float64 `yaml:"daily_cost_usd" json:"daily_cost_usd"`
		// DailyModelCalls caps improvement model calls per day: free routes cost $0, so the cost cap alone does not
		// protect a shared free quota (2026-11-10 incident).
		DailyModelCalls int `yaml:"daily_model_calls" json:"daily_model_calls"`
	} `yaml:"improvement" json:"improvement"`
	// AUL runs owner-registered workflows in the AUL VM (WebAssembly, ADR-0050); "" vm_wasm disables it.
	AUL struct {
		VMWasm         string `yaml:"vm_wasm" json:"vm_wasm"`
		MaxCalls       int    `yaml:"max_calls" json:"max_calls"`
		TimeoutSeconds int    `yaml:"timeout_seconds" json:"timeout_seconds"`
	} `yaml:"aul" json:"aul"`
	// Lab is AURA Lab for L3 brain variants (R4 remedies, ADR-0048). Off by default.
	Lab struct {
		Enabled        bool    `yaml:"enabled" json:"enabled"`
		CanaryPercent  int     `yaml:"canary_percent" json:"canary_percent"`     // share of new tasks that get a canary variant
		CanaryMinTasks int     `yaml:"canary_min_tasks" json:"canary_min_tasks"` // finished canary tasks before promotion is judged
		MaxTaskCostUSD float64 `yaml:"max_task_cost_usd" json:"max_task_cost_usd"`
	} `yaml:"lab" json:"lab"`
	// Charter is the owner-authored Charter (ADR-0024): read-only, pinned by sha256.
	Charter struct {
		File   string `yaml:"file" json:"file"`
		SHA256 string `yaml:"sha256" json:"sha256"`
	} `yaml:"charter" json:"charter"`
}

// MCPServer is an owner-declared MCP server (ADR-0020). Only the tools listed
// here are exposed, with the tier and side-effect class the owner set.
// SpecialistProfile is an owner-defined subagent profile (Blueprint P6, ADR-0046).
type SpecialistProfile struct {
	Name         string   `yaml:"name" json:"name"`
	Description  string   `yaml:"description" json:"description"`
	Tools        []string `yaml:"tools" json:"tools"` // the most it may use; always intersected with the parent's grant
	Tier         string   `yaml:"tier" json:"tier"`   // optional model tier for its work
	Instructions string   `yaml:"instructions" json:"instructions"`
}

// LoginProfile is a site login the owner allows AURA to use (ADR-0040).
type LoginProfile struct {
	Name        string   `yaml:"name" json:"name"`
	Domains     []string `yaml:"domains" json:"domains"`           // where the credentials may be typed (allowlist syntax)
	Username    string   `yaml:"username" json:"username"`         // plain text, or vault:<name>
	PasswordRef string   `yaml:"password_ref" json:"password_ref"` // vault:<name> or a 0400 file; never sent to the model
}

// Webhook is an authenticated inbound webhook (Blueprint §8.11, ADR-0034): a
// request signed with the secret raises the external event EventKey.
type Webhook struct {
	Name       string `yaml:"name" json:"name"`
	SecretFile string `yaml:"secret_file" json:"secret_file"` // >= 32 bytes, HMAC-SHA256 key
	EventKey   string `yaml:"event_key" json:"event_key"`
}

type MCPServer struct {
	Name           string             `yaml:"name" json:"name"`
	Command        []string           `yaml:"command" json:"command"`
	Env            map[string]string  `yaml:"env" json:"env"`           // non-secret values only
	KeyFile        string             `yaml:"key_file" json:"key_file"` // optional secret, passed as KeyEnv
	KeyEnv         string             `yaml:"key_env" json:"key_env"`
	TimeoutSeconds int                `yaml:"timeout_seconds" json:"timeout_seconds"`
	Tools          map[string]MCPTool `yaml:"tools" json:"tools"`
}

type MCPTool struct {
	Tier        string `yaml:"tier" json:"tier"`               // A0 | A2 | A3
	SideEffect  string `yaml:"side_effect" json:"side_effect"` // pure | read | write_idempotent | write_external
	Description string `yaml:"description" json:"description"` // owner-written; shown to the planner
}

// Default returns a config with every Blueprint default filled in.
func Default() *Config {
	c := &Config{ConfigVersion: 1, Timezone: "Asia/Jakarta"}
	c.Server.Bind = "127.0.0.1:7400"
	c.Server.TokenFile = "/var/lib/aura/api_token"
	c.Server.RatePerS = 20
	c.Database.Path = "/var/lib/aura/aura.db"
	c.Database.BackupDir = "/var/lib/aura/backups"
	c.Workspace.Root = "/var/lib/aura/workspace"
	c.Worker.Command = []string{"python3", "-I", "-m", "aura_worker"}
	c.Worker.IdleTimeoutSeconds = 60
	c.Worker.MaxWorkers = 1
	c.Worker.MaxConcurrentTasks = 1
	c.Worker.ScratchRoot = "/tmp/aura-scratch"
	c.Worker.CallTimeoutSeconds = 300
	c.Budgets.TaskDefault = TaskBudget{MaxCostUSD: 0.50, MaxIterations: 20, MaxWallSeconds: 900}
	c.Budgets.Global.DailyCostUSD = 5.00
	c.Providers.OpenRouter.BaseURL = "https://openrouter.ai/api/v1"
	c.Providers.OpenRouter.TimeoutSeconds = 120
	c.Tools.WebFetch.MaxBytes = 2_000_000
	c.Tools.WebFetch.TimeoutSeconds = 20
	c.Tools.WebSearch.Provider = "wikipedia"
	c.Tools.WebSearch.WikipediaLang = "en"
	c.Tools.WebSearch.MaxResults = 8
	c.Approvals.TTLSeconds = 1800
	c.Release.Manifest = "/usr/local/share/aura/release.json"
	c.Web.SessionHours = 12
	c.Browser.ProxyListen = ":7480"
	c.Browser.Downloads, c.Browser.MaxDownloadMB = true, 20
	c.Browser.DownloadTypes = []string{"pdf", "csv", "txt", "json", "xlsx", "xls", "docx", "png", "jpg", "jpeg", "gif", "webp", "xml", "html", "md"}
	c.L2.PythonWASM, c.L2.CacheDir = "/usr/local/share/aura/python-3.12.0.wasm", "/var/lib/aura/wasm-cache"
	c.PromptBudgetChars = map[string]int{"fast": 24000, "standard": 60000, "deep": 120000}
	c.Inputs.RemindAfterSeconds, c.Inputs.TimeoutSeconds, c.Inputs.OnTimeout = 4*3600, 48*3600, "fail"
	c.Improvement.Enabled = true
	c.Improvement.MinClassRuns, c.Improvement.SuccessRateTarget, c.Improvement.MinRepeatedFailures = 10, 0.70, 3
	c.Improvement.LookbackDays, c.Improvement.RetestRuns, c.Improvement.NoiseMargin, c.Improvement.DailyCostUSD = 14, 5, 0.10, 0.25
	c.Improvement.DailyModelCalls = 40
	c.Lab.CanaryPercent, c.Lab.CanaryMinTasks, c.Lab.MaxTaskCostUSD = 25, 6, 0.10
	c.AUL.VMWasm, c.AUL.MaxCalls, c.AUL.TimeoutSeconds = "/usr/local/share/aura/aulvm.wasm", 50, 120
	return c
}

// Load reads YAML strictly (unknown keys are errors), applies env overrides and validates.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return Parse(b, os.Getenv)
}

// Parse is Load without the file read; getenv is injectable for tests.
func Parse(b []byte, getenv func(string) string) (*Config, error) {
	c := Default()
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("config: %w", err)
	}
	if err := applyEnv(c, getenv); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// applyEnv supports AURA_<SECTION>_<KEY> overrides for scalar values only.
func applyEnv(c *Config, getenv func(string) string) error {
	str := map[string]*string{
		"AURA_SERVER_BIND":                   &c.Server.Bind,
		"AURA_SERVER_TOKEN_FILE":             &c.Server.TokenFile,
		"AURA_DATABASE_PATH":                 &c.Database.Path,
		"AURA_DATABASE_BACKUP_DIR":           &c.Database.BackupDir,
		"AURA_WORKSPACE_ROOT":                &c.Workspace.Root,
		"AURA_WORKER_SCRATCH_ROOT":           &c.Worker.ScratchRoot,
		"AURA_PROVIDERS_OPENROUTER_KEY_FILE": &c.Providers.OpenRouter.KeyFile,
		"AURA_PROVIDERS_OPENROUTER_BASE_URL": &c.Providers.OpenRouter.BaseURL,
	}
	for k, p := range str {
		if v := getenv(k); v != "" {
			*p = v
		}
	}
	num := map[string]*float64{
		"AURA_BUDGETS_GLOBAL_DAILY_COST_USD": &c.Budgets.Global.DailyCostUSD,
	}
	for k, p := range num {
		if v := getenv(k); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("config: %s: %w", k, err)
			}
			*p = f
		}
	}
	return nil
}

// Validate refuses configurations that would make the Core unsafe or ambiguous.
func (c *Config) Validate() error {
	var errs []string
	add := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	if c.ConfigVersion != 1 {
		add("config_version must be 1")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		add("timezone %q is not a valid IANA time zone", c.Timezone)
	}
	if c.Server.Bind == "" {
		add("server.bind is required")
	}
	if c.Database.Path == "" || c.Workspace.Root == "" {
		add("database.path and workspace.root are required")
	}
	if len(c.Worker.Command) == 0 {
		add("worker.command is required")
	}
	// P6 (ADR-0047): up to 4 concurrently driven tasks, one worker each; max_workers follows it.
	if c.Worker.MaxConcurrentTasks < 1 || c.Worker.MaxConcurrentTasks > 4 || c.Worker.MaxWorkers < 1 || c.Worker.MaxWorkers > 4 {
		add("worker.max_concurrent_tasks and worker.max_workers must be 1..4 (ADR-0047)")
	}
	tb := c.Budgets.TaskDefault
	if tb.MaxCostUSD <= 0 || tb.MaxIterations <= 0 || tb.MaxWallSeconds <= 0 {
		add("budgets.task_default values must be positive")
	}
	if c.Budgets.Global.DailyCostUSD <= 0 {
		add("budgets.global.daily_cost_usd must be positive")
	}
	providers := map[string]bool{"openrouter": true}
	for i, p := range c.Providers.OpenAICompatible {
		if !identRe.MatchString(p.ID) || providers[p.ID] {
			add("providers.openai_compatible[%d]: id must be unique and match %s", i, identRe)
		}
		if !(strings.HasPrefix(p.BaseURL, "https://") || PrivateHTTP(p.BaseURL)) || p.KeyFile == "" {
			add("providers.openai_compatible[%d]: base_url must be https (http only for a private host: a container name, localhost or a private IP) and key_file is required", i)
		}
		providers[p.ID] = true
	}
	for tier, routes := range c.Models {
		if !validTier(tier) {
			add("models: unknown tier %q", tier)
		}
		for i, r := range routes {
			if r.Provider != "" && !providers[r.Provider] {
				add("models.%s[%d]: unknown provider %q", tier, i, r.Provider)
			}
			if r.RouteID == "" || r.APIModelID == "" || r.DisplayName == "" {
				add("models.%s[%d]: display_name, api_model_id and route_id are required", tier, i)
			}
			switch {
			case r.Free && (r.PriceInPerMTok != 0 || r.PriceOutPerMTok != 0):
				add("models.%s[%d]: free routes must have price 0", tier, i)
			case r.Free && !r.MayLog():
				add("models.%s[%d]: free routes must declare prompt_logging: may_log", tier, i)
			case !r.Free && (r.PriceInPerMTok <= 0 || r.PriceOutPerMTok <= 0):
				add("models.%s[%d]: prices must be set (unknown cost fails closed)", tier, i)
			}
			switch r.StructuredOutput {
			case "", "native", "prompt":
			default:
				add("models.%s[%d]: structured_output must be native|prompt", tier, i)
			}
			switch r.PromptLogging {
			case "", "none", "may_log":
			default:
				add("models.%s[%d]: prompt_logging must be none|may_log", tier, i)
			}
			switch r.ReasoningEffort {
			case "", "low", "medium", "high":
			default:
				add("models.%s[%d]: reasoning_effort must be low|medium|high", tier, i)
			}
		}
	}
	switch c.Tools.WebSearch.Provider {
	case "wikipedia", "none":
	case "chromium":
		if c.Browser.Socket == "" {
			add("tools.web.search: provider chromium needs browser.socket")
		}
		for _, e := range c.Tools.WebSearch.Engines {
			if e != "bing" && e != "duckduckgo" {
				add("tools.web.search.engines: %q is not bing or duckduckgo", e)
			}
		}
	case "searxng":
		if c.Tools.WebSearch.SearxngURL == "" {
			add("tools.web.search: provider searxng needs searxng_url")
		}
	case "brave":
		if c.Tools.WebSearch.BraveKeyFile == "" {
			add("tools.web.search: provider brave needs brave_key_file")
		}
	default:
		add("tools.web.search.provider must be chromium, searxng, wikipedia, brave or none")
	}
	if c.Tools.WebSearch.SearxngURL != "" {
		if u, err := url.Parse(c.Tools.WebSearch.SearxngURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
			add("tools.web.search.searxng_url must be http(s)://host[:port][/path] without credentials or query")
		}
	}
	if c.Tools.WebSearch.MaxResults < 1 || c.Tools.WebSearch.MaxResults > 20 {
		add("tools.web.search.max_results must be 1..20")
	}
	if (c.Charter.File == "") != (c.Charter.SHA256 == "") {
		add("charter: file and sha256 go together (the Charter is pinned by hash)")
	}
	names := map[string]bool{}
	for i, s := range c.MCP.Servers {
		if !identRe.MatchString(s.Name) || names[s.Name] {
			add("mcp.servers[%d]: name must be unique and match %s", i, identRe)
		}
		names[s.Name] = true
		if len(s.Command) == 0 {
			add("mcp.servers[%d]: command is required", i)
		}
		if (s.KeyFile == "") != (s.KeyEnv == "") {
			add("mcp.servers[%d]: key_file and key_env go together", i)
		}
		for tn, tl := range s.Tools {
			if !identRe.MatchString(tn) {
				add("mcp.servers[%d].tools: bad tool name %q", i, tn)
			}
			switch tl.Tier {
			case "A0", "A2", "A3":
			default:
				add("mcp.servers[%d].tools.%s: tier must be A0, A2 or A3 (A1 is unsupported)", i, tn)
			}
			switch tl.SideEffect {
			case "pure", "read", "write_idempotent":
			case "write_external":
				if tl.Tier == "A0" {
					add("mcp.servers[%d].tools.%s: write_external tools need approval (A2) or are forbidden (A3)", i, tn)
				}
			default:
				add("mcp.servers[%d].tools.%s: side_effect must be pure, read, write_idempotent or write_external", i, tn)
			}
		}
	}
	if i := c.Improvement; i.MinClassRuns < 1 || i.MinRepeatedFailures < 1 || i.LookbackDays < 1 || i.RetestRuns < 1 ||
		i.SuccessRateTarget <= 0 || i.SuccessRateTarget > 1 || i.NoiseMargin < 0 || i.NoiseMargin > 1 || i.DailyCostUSD < 0 {
		add("improvement: thresholds must be positive; success_rate_target in (0,1]; noise_margin in [0,1]; daily_cost_usd >= 0")
	}
	for tier, n := range c.PromptBudgetChars {
		if !validTier(tier) || n < 4000 {
			add("prompt_budget_chars: keys fast|standard|deep, each at least 4000")
			break
		}
	}
	for _, c := range c.Server.DenyCIDRs {
		if _, err := netip.ParsePrefix(c); err != nil {
			add("server.deny_cidrs: %s is not a CIDR", c)
		}
	}
	if c.Web.Enabled {
		if u, err := url.Parse(c.Web.Origin); err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" {
			add("web.origin must be an https origin like https://aura.example.com")
		}
		if c.Web.SessionHours < 1 || c.Web.SessionHours > 168 {
			add("web.session_hours must be 1..168")
		}
	}
	for _, x := range c.Web.TrustedProxyCIDRs {
		if _, err := netip.ParsePrefix(x); err != nil {
			add("web.trusted_proxy_cidrs: %s is not a CIDR", x)
		}
	}
	if tg := c.Channels.Telegram; tg.Enabled && (tg.TokenRef == "" || len(tg.AllowedUserIDs) == 0) {
		add("channels.telegram: token_ref and at least one allowed_user_ids entry are required")
	}
	if l := c.Lab; l.CanaryPercent < 1 || l.CanaryPercent > 100 || l.CanaryMinTasks < 1 || l.CanaryMinTasks > 200 || l.MaxTaskCostUSD <= 0 {
		add("lab: canary_percent 1..100, canary_min_tasks 1..200 and max_task_cost_usd > 0 are required")
	}
	if c.AUL.MaxCalls < 1 || c.AUL.MaxCalls > 500 || c.AUL.TimeoutSeconds < 1 || c.AUL.TimeoutSeconds > 3600 {
		add("aul: max_calls 1..500 and timeout_seconds 1..3600")
	}
	specs := map[string]bool{}
	for _, sp := range c.Specialists {
		if !webhookNameRe.MatchString(sp.Name) || specs[sp.Name] || len(sp.Tools) == 0 || (sp.Tier != "" && !validTier(sp.Tier)) || len(sp.Instructions) > 2000 {
			add("specialists: each needs a unique name [a-z0-9-]{1,40}, tools, an optional valid tier, instructions <= 2000 chars")
			break
		}
		specs[sp.Name] = true
	}
	profiles := map[string]bool{}
	for _, l := range c.Browser.Logins {
		if !webhookNameRe.MatchString(l.Name) || profiles[l.Name] || len(l.Domains) == 0 || l.Username == "" || l.PasswordRef == "" {
			add("browser.logins: each needs a unique name [a-z0-9-]{1,40}, domains, username and password_ref")
			break
		}
		profiles[l.Name] = true
	}
	if c.Browser.MaxDownloadMB < 1 || c.Browser.MaxDownloadMB > 100 {
		add("browser.max_download_mb must be 1..100")
	}
	hookNames := map[string]bool{}
	for _, h := range c.Webhooks {
		if !webhookNameRe.MatchString(h.Name) || hookNames[h.Name] || h.SecretFile == "" || !eventKeyRe.MatchString(h.EventKey) {
			add("webhooks: each needs a unique name [a-z0-9-]{1,40}, a secret_file and an event_key [A-Za-z0-9._:-]{1,100}")
			break
		}
		hookNames[h.Name] = true
	}
	if c.Approvals.TTLSeconds <= 0 {
		add("approvals.ttl_seconds must be positive")
	}
	if in := c.Inputs; in.TimeoutSeconds <= 0 || in.RemindAfterSeconds < 0 || in.RemindAfterSeconds >= in.TimeoutSeconds ||
		(in.OnTimeout != "fail" && in.OnTimeout != "continue") {
		add("inputs: timeout_seconds must be positive, remind_after_seconds in [0, timeout_seconds), on_timeout fail|continue")
	}
	if len(errs) > 0 {
		return fmt.Errorf("config invalid: %s", strings.Join(errs, "; "))
	}
	return nil
}

var (
	webhookNameRe = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	eventKeyRe    = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,100}$`)
)

func validTier(t string) bool {
	for _, x := range Tiers {
		if x == t {
			return true
		}
	}
	return false
}

// Location returns the workspace time zone (validated at load).
func (c *Config) Location() *time.Location {
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// Hash is a stable hash of the effective config (secret paths, never values).
func (c *Config) Hash() string {
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// ReadSecret reads a secret file after checking it is a regular file (not a
// symlink), owned by the current user, with mode no wider than 0440.
// Errors name the path, never the content.
func ReadSecret(path string) (string, error) {
	if path == "" {
		return "", errors.New("secret path is empty")
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("secret %s: %w", path, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("secret %s: must be a regular file, not a symlink", path)
	}
	if perm := fi.Mode().Perm(); perm&^0o440 != 0 {
		return "", fmt.Errorf("secret %s: mode %04o is wider than 0440", path, perm)
	}
	if uid, ok := ownerUID(fi); ok && uid != os.Getuid() {
		return "", fmt.Errorf("secret %s: not owned by the Core user", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("secret %s: %w", path, err)
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "", fmt.Errorf("secret %s: empty", path)
	}
	return s, nil
}

// PrivateHTTP reports whether u is a plain-http URL of a host that cannot be on the public internet: a single-label name (a
// container on a private Docker network, e.g. a local model server), localhost, or a loopback/private/link-local IP literal.
// Local model servers rarely terminate TLS; a public host must still use https.
func PrivateHTTP(u string) bool {
	pu, err := url.Parse(u)
	if err != nil || pu.Scheme != "http" || pu.User != nil {
		return false
	}
	h := pu.Hostname()
	if h == "" {
		return false
	}
	if a, err := netip.ParseAddr(h); err == nil {
		return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast()
	}
	return h == "localhost" || !strings.Contains(h, ".")
}
