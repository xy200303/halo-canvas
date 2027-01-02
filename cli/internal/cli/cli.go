package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const DefaultGatewayPort = 19527

type RuntimeConfig struct {
	URL   string `json:"url"`
	Port  int    `json:"port,omitempty"`
	Token string `json:"token,omitempty"`
}

// ResolveRuntimeConfig discovers the local HaloCanvas single-port gateway from HALO_HOME/runtime.json,
// ~/.halocanvas/runtime.json, or GATEWAY_PORT environment variable, falling back cleanly to http://127.0.0.1:19527.
func ResolveRuntimeConfig(customHomeDir string) RuntimeConfig {
	fallbackToken := strings.TrimSpace(os.Getenv("HALO_LOCAL_TOKEN"))
	if fallbackToken == "" {
		fallbackToken = strings.TrimSpace(os.Getenv("GATEWAY_TOKEN"))
	}

	var candidateDirs []string
	if trimmedCustom := strings.TrimSpace(customHomeDir); trimmedCustom != "" {
		candidateDirs = append(candidateDirs, trimmedCustom)
	} else {
		if haloHome := strings.TrimSpace(os.Getenv("HALO_HOME")); haloHome != "" {
			candidateDirs = append(candidateDirs, haloHome)
		}
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			candidateDirs = append(candidateDirs, filepath.Join(home, ".halocanvas"))
		}
		candidateDirs = append(candidateDirs, filepath.Join(".", ".halocanvas"))
	}

	for _, dir := range candidateDirs {
		raw, err := os.ReadFile(filepath.Join(dir, "runtime.json"))
		if err != nil {
			continue
		}
		var cfg RuntimeConfig
		if json.Unmarshal(raw, &cfg) != nil {
			continue
		}
		if strings.TrimSpace(cfg.Token) == "" {
			cfg.Token = fallbackToken
		}
		if strings.TrimSpace(cfg.URL) != "" {
			cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
			return cfg
		}
		if cfg.Port > 0 {
			cfg.URL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
			return cfg
		}
	}

	port := DefaultGatewayPort
	if envPort, err := strconv.Atoi(strings.TrimSpace(os.Getenv("GATEWAY_PORT"))); err == nil && envPort > 0 {
		port = envPort
	}
	return RuntimeConfig{
		URL:   fmt.Sprintf("http://127.0.0.1:%d", port),
		Port:  port,
		Token: fallbackToken,
	}
}

func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printHelp(stdout, detectLang(args))
		return 0
	}

	cfg := ResolveRuntimeConfig("")
	client := &http.Client{Timeout: 90 * time.Second}

	switch args[0] {
	case "status":
		return runStatus(client, cfg, stdout, stderr)
	case "mcp":
		return runStdioMcpBridge(client, cfg, stdin, stdout)
	case "skill":
		if len(args) >= 2 && args[1] == "install" {
			return runSkillInstall(stdout, stderr)
		}
		writeJSONError(stderr, "INVALID_SUBCOMMAND", "expected: halo skill install")
		return 1
	case "tool":
		return runToolCommand(client, cfg, args[1:], stdin, stdout, stderr)
	case "project":
		return runProjectCommand(client, cfg, args[1:], stdout, stderr)
	case "layout":
		return runLayoutCommand(client, cfg, args[1:], stdout, stderr)
	case "replica":
		return runReplicaCommand(client, cfg, args[1:], stdout, stderr)
	case "voice":
		return runVoiceCommand(client, cfg, args[1:], stdout, stderr)
	case "pool":
		return runPoolCommand(client, cfg, args[1:], stdout, stderr)
	case "publish":
		return runPublishCommand(client, cfg, args[1:], stdout, stderr)
	case "backup":
		return runBackupCommand(client, cfg, args[1:], stdout, stderr)
	default:
		writeJSONError(stderr, "UNKNOWN_COMMAND", "unknown command: "+args[0])
		return 1
	}
}

func detectLang(args []string) string {
	for i, a := range args {
		if a == "--lang" && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(a, "--lang=") {
			return strings.TrimPrefix(a, "--lang=")
		}
	}
	if env := os.Getenv("LANG"); strings.HasPrefix(strings.ToLower(env), "en") {
		return "en-US"
	}
	return "zh-CN"
}

func printHelp(w io.Writer, lang string) {
	if strings.HasPrefix(strings.ToLower(lang), "en") {
		_, _ = fmt.Fprintln(w, `HaloCanvas Official Native CLI (halo — zero Node.js dependency)

Usage:
  halo status                                  Inspect local :19527 gateway, membership & FFmpeg status
  halo project list                            List local canvas projects in workspace
  halo layout tidy                             Auto-tidy active canvas rows (script -> prompt -> ref -> video)
  halo replica import <url>                    Parse & import Douyin/XHS/Bilibili/YouTube/X link
  halo replica split --video <key|url> [--shots N] Split video into storyboard shots with FFmpeg keyframes
  halo voice status                            Inspect "My Voice" profiles & TTS / ASR channels
  halo voice synth --text "..." [--voice NAME] Synthesize voiceover audio using selected "My Voice"
  halo pool status | check [--group ID]        Inspect or probe configured model channels
  halo publish status                          Inspect 7 social platforms & titleMax/descMax specs
  halo publish submit --platform ID --video ID --desc "..." [--title "..."]
  halo backup list | run | cloud-sync          Manage daily local canvas backups & cloud project sync
  halo tool list | schema <name> | call <name> [--input JSON] [--stdin]
  halo mcp [stdio]                             Start stdio MCP bridge for Cursor / Claude
  halo skill install                           Install ~/.agents/skills/halocanvas/SKILL.md`)
		return
	}
	_, _ = fmt.Fprintln(w, `哈喽画布官方原生命令行 (halo — Go 编译单文件，零 Node.js 环境依赖)

用法：
  halo status                                  查看本机 :19527 网关、活跃画布、FFmpeg 与会员积分状态
  halo project list                            列出本机工作区全部无限画布工程
  halo layout tidy                             自动按分镜行排版当前画布（剧本 -> 提示词 -> 参考图 -> 视频）
  halo replica import <url>                    解析抖音/小红书/B站/YouTube/X 分享口令或直链
  halo replica split --video <key|url> [--shots N] 按参考视频自动抽帧生成一键拆段复刻分镜方案
  halo voice status                            查看「我的声音」音色库与语音合成 / 转写模型渠道
  halo voice synth --text "..." [--voice NAME] 合成单句口播配音并返回真实毫秒时长 durationMs
  halo pool status | check [--group ID]        查看或探测本机与云端模型渠道连通状态
  halo publish status                          查看 7 大社交平台创作中心地址、字数限制与封面规格
  halo publish submit --platform ID --video ID --desc "..." [--title "..."]
  halo backup list | run | cloud-sync          管理画布每日自动备份（保留14天）与云端拓扑同步
  halo tool list | schema <name> | call <name> [--input JSON] [--stdin]
  halo mcp [stdio]                             启动 stdio MCP 桥接（供 Cursor / Claude / Codex 挂载）
  halo skill install                           一键安装 ~/.agents/skills/halocanvas/SKILL.md`)
}

func doLocalJSON(client *http.Client, cfg RuntimeConfig, method, path string, body []byte) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, cfg.URL+path, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", cfg.URL)
	if cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
		req.Header.Set("X-Halo-Local-Token", cfg.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return raw, resp.StatusCode, err
}

func printRawResponse(raw []byte, status int, stdout, stderr io.Writer, err error) int {
	if err != nil {
		writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
		return 1
	}
	_, _ = fmt.Fprintln(stdout, string(bytes.TrimSpace(raw)))
	if status >= 400 {
		return 1
	}
	return 0
}

func runStatus(client *http.Client, cfg RuntimeConfig, stdout, stderr io.Writer) int {
	healthRaw, _, err := doLocalJSON(client, cfg, http.MethodGet, "/health", nil)
	if err != nil {
		writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
		return 1
	}
	var health any
	_ = json.Unmarshal(healthRaw, &health)

	var commercial any
	if stateRaw, code, err := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/state", nil); err == nil && code == http.StatusOK {
		var env struct {
			Data any `json:"data"`
		}
		if json.Unmarshal(stateRaw, &env) == nil {
			commercial = env.Data
		}
	}

	var mediaCaps any
	if capRaw, code, err := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/media/capabilities", nil); err == nil && code == http.StatusOK {
		var env struct {
			Data any `json:"data"`
		}
		if json.Unmarshal(capRaw, &env) == nil {
			mediaCaps = env.Data
		}
	}

	out, _ := json.MarshalIndent(map[string]any{
		"ok":         true,
		"gateway":    cfg.URL,
		"health":     health,
		"commercial": commercial,
		"media":      mediaCaps,
	}, "", "  ")
	_, _ = fmt.Fprintln(stdout, string(out))
	return 0
}

func runProjectCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "list" {
		raw, status, err := doLocalJSON(client, cfg, http.MethodGet, "/api/storage/projects", nil)
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	writeJSONError(stderr, "INVALID_SUBCOMMAND", "expected: halo project list")
	return 1
}

func runLayoutCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "tidy" {
		return invokeCanvasToolWithAliasFallback(client, cfg, "canvas_tidy_layout", map[string]any{}, stdout, stderr)
	}
	writeJSONError(stderr, "INVALID_SUBCOMMAND", "expected: halo layout tidy")
	return 1
}

func runReplicaCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeJSONError(stderr, "MISSING_SUBCOMMAND", "expected: halo replica import <url> | split --video <storageKey_or_url> [--shots N]")
		return 1
	}
	switch args[0] {
	case "import":
		if len(args) < 2 {
			writeJSONError(stderr, "MISSING_URL", "usage: halo replica import <url_or_share_text>")
			return 1
		}
		body, _ := json.Marshal(map[string]any{"url": strings.Join(args[1:], " ")})
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/replica/import-link", body)
		return printRawResponse(raw, status, stdout, stderr, err)
	case "split":
		fs := flag.NewFlagSet("split", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		video := fs.String("video", "", "workspace video storageKey or http(s) URL")
		shots := fs.Int("shots", 3, "number of storyboard shots")
		style := fs.String("style", "", "visual style prompt prefix")
		_ = fs.Parse(args[1:])
		trimmedVideo := strings.TrimSpace(*video)
		if trimmedVideo == "" {
			writeJSONError(stderr, "MISSING_VIDEO", "usage: halo replica split --video <storageKey_or_url> [--shots N] [--style \"...\"]")
			return 1
		}
		var videoLocator map[string]any
		lowerVideo := strings.ToLower(trimmedVideo)
		if strings.HasPrefix(lowerVideo, "http://") || strings.HasPrefix(lowerVideo, "https://") {
			videoLocator = map[string]any{"url": trimmedVideo}
		} else {
			videoLocator = map[string]any{"storageKey": trimmedVideo, "collection": "media"}
		}
		body, _ := json.Marshal(map[string]any{
			"video":     videoLocator,
			"shotCount": *shots,
			"styleHint": *style,
		})
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/replica/split-shots", body)
		return printRawResponse(raw, status, stdout, stderr, err)
	default:
		writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
		return 1
	}
}

func runVoiceCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "status" || args[0] == "list" {
		raw, status, err := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/voice/status", nil)
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	if args[0] == "synth" {
		fs := flag.NewFlagSet("synth", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		text := fs.String("text", "", "narration sentence to synthesize")
		voice := fs.String("voice", "", "optional voice profile name or id")
		speed := fs.Float64("speed", 1.0, "speech speed")
		_ = fs.Parse(args[1:])
		if strings.TrimSpace(*text) == "" {
			writeJSONError(stderr, "MISSING_TEXT", "usage: halo voice synth --text \"...\"")
			return 1
		}
		body, _ := json.Marshal(map[string]any{"text": *text, "requestedVoice": *voice, "speed": *speed})
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/voice/synthesize", body)
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
	return 1
}

func runPoolCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "status" {
		raw, status, err := doLocalJSON(client, cfg, http.MethodGet, "/api/channels", nil)
		if err != nil {
			writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
			return 1
		}
		trimmed := bytes.TrimSpace(raw)
		if status == http.StatusOK && bytes.Equal(trimmed, []byte("null")) {
			_, _ = fmt.Fprintln(stdout, `{"channels":[]}`)
			return 0
		}
		return printRawResponse(raw, status, stdout, stderr, nil)
	}
	if args[0] == "check" {
		fs := flag.NewFlagSet("check", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		groupID := fs.String("group", "", "optional channel groupId to probe")
		baseURL := fs.String("base-url", "", "optional baseUrl override when api-key is provided")
		apiKey := fs.String("api-key", "", "optional apiKey for probing")
		scriptID := fs.String("script", "", "optional scriptId for probing")
		_ = fs.Parse(args[1:])

		if trimmedGroup := strings.TrimSpace(*groupID); trimmedGroup != "" {
			payload := map[string]any{"groupId": trimmedGroup}
			if v := strings.TrimSpace(*baseURL); v != "" {
				payload["baseUrl"] = v
			}
			if v := strings.TrimSpace(*apiKey); v != "" {
				payload["apiKey"] = v
			}
			if v := strings.TrimSpace(*scriptID); v != "" {
				payload["scriptId"] = v
			}
			body, _ := json.Marshal(payload)
			raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/channels/probe", body)
			return printRawResponse(raw, status, stdout, stderr, err)
		}

		chRaw, chStatus, err := doLocalJSON(client, cfg, http.MethodGet, "/api/channels", nil)
		if err != nil {
			writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
			return 1
		}
		if chStatus >= 400 {
			return printRawResponse(chRaw, chStatus, stdout, stderr, nil)
		}

		var chEnv struct {
			Channels []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				BaseURL string `json:"baseUrl"`
				Groups  []struct {
					ID        string `json:"id"`
					Name      string `json:"name"`
					HasAPIKey bool   `json:"hasApiKey"`
				} `json:"groups"`
			} `json:"channels"`
		}
		_ = json.Unmarshal(chRaw, &chEnv)

		probes := make([]map[string]any, 0)
		for _, ch := range chEnv.Channels {
			if ch.ID == "halo-official" || strings.TrimSpace(ch.BaseURL) == "" {
				continue
			}
			for _, grp := range ch.Groups {
				if !grp.HasAPIKey {
					continue
				}
				probeBody, _ := json.Marshal(map[string]any{"groupId": grp.ID})
				pRaw, _, pErr := doLocalJSON(client, cfg, http.MethodPost, "/api/channels/probe", probeBody)
				var pObj map[string]any
				if pErr == nil && json.Unmarshal(pRaw, &pObj) == nil {
					pObj["channelId"] = ch.ID
					pObj["channelName"] = ch.Name
					pObj["groupId"] = grp.ID
					pObj["groupName"] = grp.Name
					probes = append(probes, pObj)
				}
			}
		}

		var officialState map[string]any
		if stRaw, stCode, stErr := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/state", nil); stErr == nil && stCode == http.StatusOK {
			var stEnv struct {
				Data map[string]any `json:"data"`
			}
			if json.Unmarshal(stRaw, &stEnv) == nil {
				officialState = map[string]any{
					"signedIn":              stEnv.Data["signedIn"],
					"cloudReachable":        stEnv.Data["cloudReachable"],
					"officialChannelActive": stEnv.Data["officialChannelActive"],
				}
			}
		}

		out, _ := json.MarshalIndent(map[string]any{
			"ok":       true,
			"official": officialState,
			"probes":   probes,
		}, "", "  ")
		_, _ = fmt.Fprintln(stdout, string(out))
		return 0
	}
	writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
	return 1
}

func runPublishCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "status" {
		raw, status, err := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/publisher/platforms", nil)
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	if args[0] == "submit" {
		fs := flag.NewFlagSet("submit", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		platform := fs.String("platform", "douyin", "target social platform")
		video := fs.String("video", "", "composed video node id")
		cover := fs.String("cover", "", "optional cover image node id")
		title := fs.String("title", "", "post title")
		desc := fs.String("desc", "", "post description")
		topics := fs.String("topics", "", "optional comma-separated hashtags")
		_ = fs.Parse(args[1:])
		payload := map[string]any{
			"platform":    *platform,
			"videoNodeId": *video,
			"title":       *title,
			"description": *desc,
		}
		if trimmedCover := strings.TrimSpace(*cover); trimmedCover != "" {
			payload["coverNodeId"] = trimmedCover
		}
		if trimmedTopics := strings.TrimSpace(*topics); trimmedTopics != "" {
			parts := strings.Split(trimmedTopics, ",")
			cleanTopics := make([]string, 0, len(parts))
			for _, p := range parts {
				if t := strings.TrimSpace(p); t != "" {
					cleanTopics = append(cleanTopics, t)
				}
			}
			if len(cleanTopics) > 0 {
				payload["topics"] = cleanTopics
			}
		}
		body, _ := json.Marshal(payload)
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/publisher/validate", body)
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
	return 1
}

func runBackupCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "list" {
		raw, status, err := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/backups", nil)
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	switch args[0] {
	case "run":
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/backups/run", []byte(`{}`))
		return printRawResponse(raw, status, stdout, stderr, err)
	case "cloud-sync":
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/backups/cloud-sync", []byte(`{}`))
		if err == nil && status == http.StatusNotFound {
			raw, status, err = doLocalJSON(client, cfg, http.MethodPost, "/api/halo/backups/run", []byte(`{}`))
		}
		return printRawResponse(raw, status, stdout, stderr, err)
	default:
		writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
		return 1
	}
}

func matchesToolName(candidate, requested string) bool {
	if candidate == requested {
		return true
	}
	for _, prefix := range []string{
		"plugin_call_builtin_",
		"plugin_read_builtin_",
		"plugin_builtin_",
	} {
		if candidate == prefix+requested {
			return true
		}
	}
	return false
}

type pluginToolDescriptor struct {
	Name    string         `json:"name"`
	Binding string         `json:"binding"`
	Raw     map[string]any `json:"-"`
}

func lookupPluginToolDescriptor(client *http.Client, cfg RuntimeConfig, requested string) (pluginToolDescriptor, bool) {
	raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/tools/list", []byte(`{}`))
	if err != nil || status >= 400 {
		return pluginToolDescriptor{}, false
	}
	var env struct {
		OK     bool             `json:"ok"`
		Result []map[string]any `json:"result"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return pluginToolDescriptor{}, false
	}
	for _, item := range env.Result {
		name, _ := item["name"].(string)
		if matchesToolName(name, requested) {
			binding, _ := item["binding"].(string)
			return pluginToolDescriptor{
				Name:    name,
				Binding: strings.TrimSpace(binding),
				Raw:     item,
			}, true
		}
	}
	return pluginToolDescriptor{}, false
}

func isAlreadyWrappedPluginInput(inputObj map[string]any) bool {
	if len(inputObj) != 2 && len(inputObj) != 3 {
		return false
	}
	bindingVal, hasBinding := inputObj["binding"].(string)
	_, hasNestedInput := inputObj["input"].(map[string]any)
	return hasBinding && strings.TrimSpace(bindingVal) != "" && hasNestedInput
}

func invokeCanvasToolWithAliasFallback(
	client *http.Client,
	cfg RuntimeConfig,
	toolName string,
	inputObj map[string]any,
	stdout, stderr io.Writer,
) int {
	if strings.HasPrefix(toolName, "plugin_call_") || strings.HasPrefix(toolName, "plugin_read_") {
		callInput := inputObj
		if !isAlreadyWrappedPluginInput(inputObj) {
			if desc, ok := lookupPluginToolDescriptor(client, cfg, toolName); ok && desc.Binding != "" {
				callInput = map[string]any{
					"binding": desc.Binding,
					"input":   inputObj,
				}
			}
		}
		reqBytes, _ := json.Marshal(map[string]any{"name": toolName, "input": callInput})
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/tools", reqBytes)
		return printRawResponse(raw, status, stdout, stderr, err)
	}

	reqBytes, _ := json.Marshal(map[string]any{"name": toolName, "input": inputObj})
	raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/tools", reqBytes)
	if err != nil {
		writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
		return 1
	}
	if status >= 400 && !strings.HasPrefix(toolName, "plugin_") && strings.Contains(string(raw), "UNKNOWN_TOOL") {
		if desc, ok := lookupPluginToolDescriptor(client, cfg, toolName); ok && desc.Name != "" {
			callInput := inputObj
			if desc.Binding != "" && !isAlreadyWrappedPluginInput(inputObj) {
				callInput = map[string]any{
					"binding": desc.Binding,
					"input":   inputObj,
				}
			}
			aliasBytes, _ := json.Marshal(map[string]any{"name": desc.Name, "input": callInput})
			if raw2, status2, err2 := doLocalJSON(client, cfg, http.MethodPost, "/api/tools", aliasBytes); err2 == nil {
				raw, status = raw2, status2
			}
		}
	}
	_, _ = fmt.Fprintln(stdout, string(bytes.TrimSpace(raw)))
	if status >= 400 {
		return 1
	}
	return 0
}

func runToolCommand(client *http.Client, cfg RuntimeConfig, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeJSONError(stderr, "MISSING_SUBCOMMAND", "expected: halo tool list | schema <name> | call <name>")
		return 1
	}

	switch args[0] {
	case "list":
		raw, _, err := doLocalJSON(client, cfg, http.MethodPost, "/api/tools/list", []byte(`{}`))
		if err != nil {
			writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
			return 1
		}
		_, _ = fmt.Fprintln(stdout, string(bytes.TrimSpace(raw)))
		return 0

	case "schema":
		if len(args) < 2 {
			writeJSONError(stderr, "MISSING_TOOL_NAME", "usage: halo tool schema <tool_name>")
			return 1
		}
		raw, _, err := doLocalJSON(client, cfg, http.MethodPost, "/api/tools/list", []byte(`{}`))
		if err != nil {
			writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
			return 1
		}
		var env struct {
			OK     bool             `json:"ok"`
			Result []map[string]any `json:"result"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			writeJSONError(stderr, "INVALID_RESPONSE", err.Error())
			return 1
		}
		for _, item := range env.Result {
			if name, _ := item["name"].(string); matchesToolName(name, args[1]) {
				pretty, _ := json.MarshalIndent(map[string]any{"ok": true, "tool": item}, "", "  ")
				_, _ = fmt.Fprintln(stdout, string(pretty))
				return 0
			}
		}
		if mcpRaw, mcpStatus, mcpErr := doLocalJSON(
			client,
			cfg,
			http.MethodPost,
			"/mcp",
			[]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`),
		); mcpErr == nil && mcpStatus == http.StatusOK {
			var mcpEnv struct {
				Result struct {
					Tools []map[string]any `json:"tools"`
				} `json:"result"`
			}
			if json.Unmarshal(mcpRaw, &mcpEnv) == nil {
				for _, item := range mcpEnv.Result.Tools {
					if name, _ := item["name"].(string); matchesToolName(name, args[1]) {
						pretty, _ := json.MarshalIndent(map[string]any{"ok": true, "tool": item}, "", "  ")
						_, _ = fmt.Fprintln(stdout, string(pretty))
						return 0
					}
				}
			}
		}
		writeJSONError(stderr, "TOOL_NOT_FOUND", args[1])
		return 1

	case "call":
		if len(args) < 2 {
			writeJSONError(stderr, "MISSING_TOOL_NAME", "usage: halo tool call <tool_name> [--input JSON] [--stdin]")
			return 1
		}
		toolName := args[1]
		fs := flag.NewFlagSet("call", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		inputStr := fs.String("input", "{}", "JSON arguments")
		useStdin := fs.Bool("stdin", false, "Read JSON arguments from stdin")
		_ = fs.Parse(args[2:])

		payloadText := *inputStr
		if *useStdin {
			data, err := io.ReadAll(stdin)
			if err != nil {
				writeJSONError(stderr, "STDIN_READ_ERROR", err.Error())
				return 1
			}
			payloadText = strings.TrimSpace(string(data))
			if payloadText == "" {
				payloadText = "{}"
			}
		}

		var inputObj map[string]any
		if err := json.Unmarshal([]byte(payloadText), &inputObj); err != nil {
			writeJSONError(stderr, "INVALID_JSON_INPUT", err.Error())
			return 1
		}
		return invokeCanvasToolWithAliasFallback(client, cfg, toolName, inputObj, stdout, stderr)

	default:
		writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
		return 1
	}
}

func runStdioMcpBridge(client *http.Client, cfg RuntimeConfig, stdin io.Reader, stdout io.Writer) int {
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		req, err := http.NewRequest(http.MethodPost, cfg.URL+"/mcp", bytes.NewReader(line))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Origin", cfg.URL)
		if cfg.Token != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.Token)
			req.Header.Set("X-Halo-Local-Token", cfg.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			errFrame, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      nil,
				"error":   map[string]any{"code": -32000, "message": err.Error()},
			})
			_, _ = fmt.Fprintln(stdout, string(errFrame))
			continue
		}
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusNoContent {
			continue
		}
		if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 {
			_, _ = fmt.Fprintln(stdout, string(trimmed))
		}
	}
	return 0
}

func runSkillInstall(stdout, stderr io.Writer) int {
	home, err := os.UserHomeDir()
	if err != nil {
		writeJSONError(stderr, "HOME_DIR_ERROR", err.Error())
		return 1
	}
	dst := filepath.Join(home, ".agents", "skills", "halocanvas", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		writeJSONError(stderr, "MKDIR_ERROR", err.Error())
		return 1
	}
	content, err := loadBundledOrDefaultSkill()
	if err != nil {
		writeJSONError(stderr, "SKILL_WRITE_ERROR", err.Error())
		return 1
	}
	if err := os.WriteFile(dst, content, 0o644); err != nil {
		writeJSONError(stderr, "SKILL_WRITE_ERROR", err.Error())
		return 1
	}
	out, _ := json.MarshalIndent(map[string]any{"ok": true, "installed_skill_path": dst}, "", "  ")
	_, _ = fmt.Fprintln(stdout, string(out))
	return 0
}

func loadBundledOrDefaultSkill() ([]byte, error) {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "..", "skill", "SKILL.md")
		if raw, err := os.ReadFile(candidate); err == nil && len(raw) > 0 {
			return raw, nil
		}
	}
	const embeddedFallback = "---\nname: halocanvas\ndescription: Control HaloCanvas (哈喽画布) infinite canvas, FFmpeg speech-led video composition, voice cloning, shot replica, and 7-platform publishing via native halo CLI.\n---\n\n# HaloCanvas Skill\n\n- `halo status`\n- `halo tool list`\n- `halo tool schema <name>`\n- `halo tool call <name> --input '{...}'`\n- `halo replica import <url>`\n- `halo replica split --video <storageKey_or_url> --shots 6`\n- `halo voice synth --text '...'`\n- `halo pool status`\n- `halo publish status`\n"
	if len(embeddedFallback) == 0 {
		return nil, errors.New("empty skill content")
	}
	return []byte(embeddedFallback), nil
}

func writeJSONError(w io.Writer, code, msg string) {
	raw, _ := json.Marshal(map[string]any{
		"ok":      false,
		"code":    code,
		"message": msg,
	})
	_, _ = fmt.Fprintln(w, string(raw))
}
