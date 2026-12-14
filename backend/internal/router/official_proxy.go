package router

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/module/iam"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
)

func grantWelcomeIfNewUser(ctx context.Context, ct *Container, res *iam.AuthResult) {
	if res == nil || !res.IsNewUser {
		return
	}
	welcome := ct.Admin.GetSystemSettings(ctx).NewUserWelcomeYuan
	if welcome.IsPositive() {
		_, _ = ct.Billing.GrantWelcomeBalanceOnce(ctx, res.User.Phone, welcome)
	}
}

var pluginIndexCache = struct {
	mu        sync.RWMutex
	sourceURL string
	payload   []byte
	expiresAt time.Time
}{}

func resolveRelativeAgainstRegistry(base *url.URL, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || base == nil {
		return trimmed
	}
	ref, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	return base.ResolveReference(ref).String()
}

func handlePluginRegistryIndex(c *gin.Context, ct *Container) {
	emptyIndex := []byte(`{"version":1,"plugins":[]}`)
	regURL := strings.TrimSpace(ct.Admin.GetSystemSettings(c.Request.Context()).PluginRegistryURL)
	if regURL == "" {
		c.Data(http.StatusOK, "application/json; charset=utf-8", emptyIndex)
		return
	}

	now := time.Now()
	pluginIndexCache.mu.RLock()
	cachedURL := pluginIndexCache.sourceURL
	cachedBytes := pluginIndexCache.payload
	cachedExp := pluginIndexCache.expiresAt
	pluginIndexCache.mu.RUnlock()

	if cachedURL == regURL && len(cachedBytes) > 0 && now.Before(cachedExp) {
		c.Data(http.StatusOK, "application/json; charset=utf-8", cachedBytes)
		return
	}

	baseParsed, parseErr := url.Parse(regURL)
	if parseErr != nil {
		c.Data(http.StatusOK, "application/json; charset=utf-8", emptyIndex)
		return
	}

	httpc := &http.Client{Timeout: 5 * time.Second}
	req, reqErr := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, regURL, nil)
	if reqErr == nil {
		if resp, doErr := httpc.Do(req); doErr == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
				var parsed map[string]any
				if json.Unmarshal(raw, &parsed) == nil && parsed["version"] != nil {
					if pluginsSlice, ok := parsed["plugins"].([]any); ok {
						filtered := make([]any, 0, len(pluginsSlice))
						for _, item := range pluginsSlice {
							pm, ok := item.(map[string]any)
							if !ok {
								continue
							}
							pName, _ := pm["name"].(string)
							pID, _ := pm["id"].(string)
							if pName == "canvas-plugin-webdav-sync" || pID == "webdav-sync" {
								continue
							}
							if iconStr, ok := pm["icon"].(string); ok && iconStr != "" {
								pm["icon"] = resolveRelativeAgainstRegistry(baseParsed, iconStr)
							}
							if versMap, ok := pm["versions"].(map[string]any); ok {
								for _, vObj := range versMap {
									if vm, ok := vObj.(map[string]any); ok {
										if tb, ok := vm["tarball"].(string); ok && tb != "" {
											vm["tarball"] = resolveRelativeAgainstRegistry(baseParsed, tb)
										}
									}
								}
							}
							filtered = append(filtered, pm)
						}
						parsed["plugins"] = filtered
					}
					if normalized, mErr := json.Marshal(parsed); mErr == nil {
						pluginIndexCache.mu.Lock()
						pluginIndexCache.sourceURL = regURL
						pluginIndexCache.payload = normalized
						pluginIndexCache.expiresAt = now.Add(5 * time.Minute)
						pluginIndexCache.mu.Unlock()
						c.Data(http.StatusOK, "application/json; charset=utf-8", normalized)
						return
					}
				}
			}
		}
	}

	if cachedURL == regURL && len(cachedBytes) > 0 {
		c.Data(http.StatusOK, "application/json; charset=utf-8", cachedBytes)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", emptyIndex)
}

func handlePromptFeed(c *gin.Context, ct *Container) {
	items, err := ct.Content.GetPromptFeed(c.Request.Context(), response.Locale(c), c.Query("category"), c.Query("q"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	catSeen := make(map[string]bool)
	tagSeen := make(map[string]bool)
	categories := make([]string, 0, 8)
	tags := make([]string, 0, 16)
	for _, it := range items {
		if it.Category != "" && !catSeen[it.Category] {
			catSeen[it.Category] = true
			categories = append(categories, it.Category)
		}
		for _, tg := range it.Tags {
			if tg != "" && !tagSeen[tg] {
				tagSeen[tg] = true
				tags = append(tags, tg)
			}
		}
	}
	response.OK(c, gin.H{
		"items":      items,
		"categories": categories,
		"tags":       tags,
		"total":      len(items),
	})
}

func serveOfficialDemoMedia(c *gin.Context) {
	name := strings.ToLower(c.Param("name"))
	switch {
	case strings.HasSuffix(name, ".png"):
		img := image.NewRGBA(image.Rect(0, 0, 640, 360))
		for y := 0; y < 360; y++ {
			for x := 0; x < 640; x++ {
				r := uint8(18 + (x*24)/640)
				g := uint8(22 + (y*28)/360)
				b := uint8(34 + ((x+y)*42)/1000)
				if (x == 64 || x == 576) && y >= 54 && y <= 306 || (y == 54 || y == 306) && x >= 64 && x <= 576 {
					r, g, b = 75, 131, 242
				}
				img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		c.Data(http.StatusOK, "image/png", buf.Bytes())

	case strings.HasSuffix(name, ".wav") || strings.HasSuffix(name, ".mp3"):
		const sampleRate = 24000
		durMs, _ := strconv.Atoi(c.Query("dur_ms"))
		if durMs < 1200 || durMs > 25000 {
			durMs = 2400
		}
		numSamples := (sampleRate * durMs) / 1000
		dataSize := uint32(numSamples * 2)
		var buf bytes.Buffer
		buf.WriteString("RIFF")
		_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
		buf.WriteString("WAVEfmt ")
		_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
		buf.WriteString("data")
		_ = binary.Write(&buf, binary.LittleEndian, dataSize)
		for i := 0; i < numSamples; i++ {
			t := float64(i) / float64(sampleRate)
			env := 0.5 + 0.5*math.Sin(2*math.Pi*3.6*t)
			amp := int16(math.Sin(2*math.Pi*196*t) * 1600 * env)
			_ = binary.Write(&buf, binary.LittleEndian, amp)
		}
		c.Data(http.StatusOK, "audio/wav", buf.Bytes())

	default:
		ftyp := []byte{
			0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p',
			'i', 's', 'o', 'm', 0x00, 0x00, 0x02, 0x00,
			'i', 's', 'o', 'm', 'i', 's', 'o', '2',
		}
		c.Data(http.StatusOK, "video/mp4", ftyp)
	}
}
