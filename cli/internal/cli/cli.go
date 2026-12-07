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

// ResolveRuntimeConfig discovers the local HaloCanvas single-port gateway from ~/.halocanvas/runtime.json
// or GATEWAY_PORT environment variable, falling back cleanly to http://127.0.0.1:19527.
func ResolveRuntimeConfig(customHomeDir string) RuntimeConfig {
	baseDir := customHomeDir
	if baseDir == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			baseDir = filepath.Join(home, ".halocanvas")
		}
	}
	if baseDir != "" {
		raw, err := os.ReadFile(filepath.Join(baseDir, "runtime.json"))
		if err == nil {
			var cfg RuntimeConfig
			if json.Unmarshal(raw, &cfg) == nil {
				if strings.TrimSpace(cfg.URL) != "" {
					cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
					return cfg
				}
				if cfg.Port > 0 {
					cfg.URL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
					return cfg
				}
			}
		}
	}
	port := DefaultGatewayPort
	if envPort, err := strconv.Atoi(strings.TrimSpace(os.Getenv("GATEWAY_PORT"))); err == nil && envPort > 0 {
		port = envPort
	}
	return RuntimeConfig{
		URL:   fmt.Sprintf("http://127.0.0.1:%d", port),
		Port:  port,
		Token: strings.TrimSpace(os.Getenv("GATEWAY_TOKEN")),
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
  halo replica split [--shots N]               Split into storyboard shots with YuNet face framing anchors
  halo voice status                            Inspect "My Voice" profiles & Qwen3-TTS / Whisper endpoints
  halo voice synth --text "..." [--voice NAME] Synthesize voiceover WAV using selected "My Voice"
  halo pool status | check                     Inspect or self-check Muse / Doubao account traffic pool
  halo publish status                          Inspect 7 social platforms, accounts & titleMax/descMax
  halo publish submit --platform ID --video ID --desc "..." [--title "..."]
  halo backup list | run | cloud-sync          Manage daily local canvas backups & COS/OSS cloud sync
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
  halo replica split [--shots N]               生成带 YuNet 人脸构图锚点的一键拆段复刻分镜方案
  halo voice status                            查看「我的声音」音色库与千问 Qwen3-TTS / 语音转写配置
  halo voice synth --text "..." [--voice NAME] 合成单句口播配音 WAV 并返回真实毫秒时长 durationMs
  halo pool status | check                     查看或自检 Muse 新老接口 / 豆包螺旋账号流量池
  halo publish status                          查看 7 大社交平台账号绑定、字数限制与直接发布开关
  halo publish submit --platform ID --video ID --desc "..." [--title "..."]
  halo backup list | run | cloud-sync          管理画布每日自动备份（保留14天）与云端 COS/OSS 同步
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
		writeJSONError(stderr, "MISSING_SUBCOMMAND", "expected: halo replica import <url> | split [--shots N]")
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
		shots := fs.Int("shots", 3, "number of storyboard shots")
		style := fs.String("style", "", "visual style prompt prefix")
		_ = fs.Parse(args[1:])
		body, _ := json.Marshal(map[string]any{"shotCount": *shots, "styleHint": *style})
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
		raw, status, err := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/pool/status", nil)
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	if args[0] == "check" {
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/pool/self-check", []byte(`{}`))
		return printRawResponse(raw, status, stdout, stderr, err)
	}
	writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
	return 1
}

func runPublishCommand(client *http.Client, cfg RuntimeConfig, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "status" {
		raw, status, err := doLocalJSON(client, cfg, http.MethodGet, "/api/halo/publisher/status", nil)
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
		_ = fs.Parse(args[1:])
		body, _ := json.Marshal(map[string]any{
			"platform":    *platform,
			"videoNodeId": *video,
			"coverNodeId": *cover,
			"title":       *title,
			"description": *desc,
		})
		raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/halo/publisher/publish", body)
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
		return printRawResponse(raw, status, stdout, stderr, err)
	default:
		writeJSONError(stderr, "UNKNOWN_SUBCOMMAND", args[0])
		return 1
	}
}

func matchesToolName(candidate, requested string) bool {
	return candidate == requested || candidate == "plugin_builtin_"+requested
}

func invokeCanvasToolWithAliasFallback(
	client *http.Client,
	cfg RuntimeConfig,
	toolName string,
	inputObj map[string]any,
	stdout, stderr io.Writer,
) int {
	reqBytes, _ := json.Marshal(map[string]any{"name": toolName, "input": inputObj})
	raw, status, err := doLocalJSON(client, cfg, http.MethodPost, "/api/tools", reqBytes)
	if err != nil {
		writeJSONError(stderr, "GATEWAY_UNREACHABLE", err.Error())
		return 1
	}
	if status >= 400 && !strings.HasPrefix(toolName, "plugin_") && strings.Contains(string(raw), "UNKNOWN_TOOL") {
		aliasBytes, _ := json.Marshal(map[string]any{"name": "plugin_builtin_" + toolName, "input": inputObj})
		raw2, status2, err2 := doLocalJSON(client, cfg, http.MethodPost, "/api/tools", aliasBytes)
		if err2 == nil {
			raw, status = raw2, status2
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
	const embeddedFallback = "---\nname: halocanvas\ndescription: Control HaloCanvas (哈喽画布) infinite canvas, FFmpeg speech-led video composition, voice cloning, shot replica, and 7-platform publishing via native halo CLI.\n---\n\n# HaloCanvas Skill\n\n- `halo status`\n- `halo tool list`\n- `halo tool schema <name>`\n- `halo tool call <name> --input '{...}'`\n- `halo replica import <url>`\n- `halo voice synth --text '...'`\n- `halo publish status`\n"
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
