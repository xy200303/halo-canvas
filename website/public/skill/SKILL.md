---
name: halocanvas
description: Control the local HaloCanvas (哈喽画布) infinite canvas, storyboard replica, voice cloning, FFmpeg speech-led video composition, and 7-platform social publishing via the zero-dependency native `halo` CLI or `:19527/mcp`.
---

# HaloCanvas (`halo`) Agent Skill & Production Workflow Guide

HaloCanvas runs a single-port local gateway on `http://127.0.0.1:19527` (auto-discovered from `~/.halocanvas/runtime.json`), exposing both Streamable HTTP `/mcp` and the native Go `halo` CLI.

## 1. Core CLI & MCP Tool Discovery

```bash
halo status                                              # Inspect gateway, FFmpeg, and membership credits
halo tool list                                           # List all builtin & plugin canvas tools
halo tool schema canvas_compose_video                    # Inspect JSON Schema for a tool
halo tool call canvas_get_state --input "{}"             # Read active canvas summary
halo replica import "https://v.douyin.com/..."           # Import link or share copy
halo replica split --video import_vid_01 --shots 6       # Split workspace video into storyboard shots
halo voice synth --text "这一句旁白控制在三十五字以内"    # Synthesize voiceover using "My Voice"
halo layout tidy                                         # Auto-tidy storyboard rows
halo pool status                                         # Inspect configured model channels
halo publish status                                      # Check 7 social platform specs & titleMax/descMax
halo publish submit --platform douyin --video v1 --desc "短片正文" --title "短片标题"
halo backup cloud-sync                                   # Create local snapshot & sync canvas topology to cloud
```

## 2. Standard Storyboard -> Voiceover -> Video -> Speech-Led Composition -> Publish SOP

1. **Inspect Existing Canvas First**: Call `canvas_get_state` before creating nodes; reuse existing script/config nodes rather than duplicating, and **never hardcode `x, y` coordinates** when creating nodes.
2. **One Narration Sentence = One Shot**:
   - Split script into short narration sentences (`<= 35~40` Chinese characters / `< 9s` speech) in individual `text` nodes (put only spoken text inside, no labels).
   - Launch voiceover (`canvas_generate_audio`, omitting `audioVoice` uses the user's selected「我的声音」) AND `10s` video generation (`canvas_create_generation_flow` with `mode: "video", seconds: "10"`, specifying clean visuals with no subtitles/talking mouths) **concurrently**.
3. **Speech-Led Composition (`canvas_compose_video`)**:
   - Once all shot videos and voiceovers finish (`generation_get_status`), call `canvas_compose_video` with `segments: [{ videoNodeId, voiceNodeId }]`, `fit: "audio"` (default: trims each shot `0.4s` after its voiceover ends, replacing raw shot audio), and optional `musicNodeId` (`musicVolume: 0.2`).
   - Tidy rows via `canvas_tidy_layout`.
4. **Multi-Platform Publishing (`publisher_status` -> `canvas_publish`)**:
   - Always check `publisher_status` first for `titleMax` / `descMax` / `supportsCover` (`x` does NOT support `coverNodeId`).
   - By default `canvas_publish` stages the post into the confirmation window unless the user enabled `allowDirectPublish`.
