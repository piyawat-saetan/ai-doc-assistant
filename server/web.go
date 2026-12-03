package main

import (
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// serveWeb serves the built web app (web/dist) from dir on every path the API does not use.
// A path that is not a file gets index.html, so the page loads from any URL.
func serveWeb(r *gin.Engine, dir string) {
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		log.Printf("warning: WEB_DIR=%s has no index.html; the web app is not served", dir)
		return
	}
	files := http.Dir(dir) // http.Dir refuses paths that climb out of dir
	r.NoRoute(func(c *gin.Context) {
		p := path.Clean("/" + c.Request.URL.Path)
		if strings.HasPrefix(p, "/api/") || (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if f, err := files.Open(p); err == nil {
			st, err := f.Stat()
			f.Close()
			if err == nil && !st.IsDir() {
				c.FileFromFS(p, files)
				return
			}
		}
		c.File(index)
	})
	log.Printf("serving the web app from %s", dir)
}
