package router

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/response"
)

func resolveStaticDir(raw string) (absDir string, cleanPrefix string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", "", false
	}
	indexFile := filepath.Join(abs, "index.html")
	if info, statErr := os.Stat(indexFile); statErr != nil || info.IsDir() {
		return "", "", false
	}
	return abs, abs + string(filepath.Separator), true
}

// MountStaticSites 同时托管 Astro 官网（`/`）与 Shadcn 运营管理后台 SPA（`/console/`）。
func MountStaticSites(r *gin.Engine, siteDistDir, spaDistDir string) {
	absSite, sitePrefix, hasSite := resolveStaticDir(siteDistDir)
	absSPA, spaPrefix, hasSPA := resolveStaticDir(spaDistDir)

	var site404Bytes []byte
	if hasSite {
		if b, err := os.ReadFile(filepath.Join(absSite, "404.html")); err == nil {
			site404Bytes = b
		}
	}

	r.NoRoute(func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			response.Fail(c, errs.NotFound())
			return
		}
		reqPath := c.Request.URL.Path
		if strings.HasPrefix(reqPath, "/api/") ||
			strings.HasPrefix(reqPath, "/admin/api/") ||
			strings.HasPrefix(reqPath, "/gw/") ||
			strings.HasPrefix(reqPath, "/webhooks/") {
			response.Fail(c, errs.NotFound())
			return
		}

		if hasSPA {
			if reqPath == "/console" || reqPath == "/admin" || reqPath == "/admin/" {
				c.Redirect(http.StatusFound, "/console/")
				return
			}
			if reqPath == "/login" {
				target := "/console/login"
				if rawQ := c.Request.URL.RawQuery; rawQ != "" {
					target += "?" + rawQ
				}
				c.Redirect(http.StatusFound, target)
				return
			}
			if strings.HasPrefix(reqPath, "/console/") {
				sub := strings.TrimPrefix(reqPath, "/console/")
				cleanSub := strings.TrimPrefix(path.Clean("/"+sub), "/")
				if cleanSub != "" && cleanSub != "." {
					candidate := filepath.Join(absSPA, filepath.FromSlash(cleanSub))
					if strings.HasPrefix(candidate, spaPrefix) {
						if st, sErr := os.Stat(candidate); sErr == nil && !st.IsDir() {
							if strings.HasPrefix(cleanSub, "assets/") {
								c.Header("Cache-Control", "public, max-age=31536000, immutable")
							}
							c.File(candidate)
							return
						}
					}
				}
				c.Header("Cache-Control", "no-cache")
				c.File(filepath.Join(absSPA, "index.html"))
				return
			}
			if !hasSite && reqPath == "/" {
				c.Redirect(http.StatusFound, "/console/")
				return
			}
		}

		if hasSite {
			if reqPath == "/" {
				c.Header("Cache-Control", "no-cache")
				c.File(filepath.Join(absSite, "index.html"))
				return
			}
			cleanRel := strings.TrimPrefix(path.Clean("/"+reqPath), "/")
			if cleanRel != "" && cleanRel != "." {
				fsRel := filepath.FromSlash(cleanRel)
				exactCandidate := filepath.Join(absSite, fsRel)
				if strings.HasPrefix(exactCandidate, sitePrefix) {
					if st, sErr := os.Stat(exactCandidate); sErr == nil && !st.IsDir() {
						if strings.HasPrefix(cleanRel, "_astro/") {
							c.Header("Cache-Control", "public, max-age=31536000, immutable")
						}
						c.File(exactCandidate)
						return
					}
					dirIndex := filepath.Join(exactCandidate, "index.html")
					if strings.HasPrefix(dirIndex, sitePrefix) {
						if st, sErr := os.Stat(dirIndex); sErr == nil && !st.IsDir() {
							c.Header("Cache-Control", "no-cache")
							c.File(dirIndex)
							return
						}
					}
					htmlCandidate := exactCandidate + ".html"
					if strings.HasPrefix(htmlCandidate, sitePrefix) {
						if st, sErr := os.Stat(htmlCandidate); sErr == nil && !st.IsDir() {
							c.Header("Cache-Control", "no-cache")
							c.File(htmlCandidate)
							return
						}
					}
				}
			}
			if len(site404Bytes) > 0 {
				c.Header("Cache-Control", "no-cache")
				c.Data(http.StatusNotFound, "text/html; charset=utf-8", site404Bytes)
				return
			}
		}

		response.Fail(c, errs.NotFound())
	})
}
