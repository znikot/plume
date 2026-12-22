package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	oauthGoogleBundleFile  = "oauth-google.json"
	oauthOutlookBundleFile = "oauth-outlook.json"
)

// shipResourcesDir 返回随应用分发的资源目录（mygo build 会将项目 resources/ 复制到此处）。
func shipResourcesDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil && real != "" {
		exe = real
	}
	dir := filepath.Dir(exe)
	if filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
		return filepath.Join(filepath.Dir(dir), "Resources")
	}
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(exe), ".exe") {
		return dir
	}
	if goBuildTempDir(dir) {
		if wd, err := os.Getwd(); err == nil {
			return filepath.Join(wd, "resources")
		}
	}
	return dir
}

func goBuildTempDir(dir string) bool {
	for d, i := dir, 0; i < 3; d, i = filepath.Dir(d), i+1 {
		if strings.HasPrefix(filepath.Base(d), "go-build") {
			return true
		}
	}
	return false
}

func loadOAuthClientFileFromBundle(fileName string) (OAuthClientFile, bool) {
	resDir := shipResourcesDir()
	if resDir == "" {
		return OAuthClientFile{}, false
	}
	path := filepath.Join(resDir, fileName)
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return OAuthClientFile{}, false
	}
	var f OAuthClientFile
	if json.Unmarshal(data, &f) != nil {
		return OAuthClientFile{}, false
	}
	id, _ := extractOAuthClient(f)
	if id == "" {
		return OAuthClientFile{}, false
	}
	return f, true
}

func loadOAuthClientFromBundle(fileName string) (clientID, clientSecret string) {
	f, ok := loadOAuthClientFileFromBundle(fileName)
	if !ok {
		return "", ""
	}
	return extractOAuthClient(f)
}