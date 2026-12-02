package lang

import (
	"bufio"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed defaults/en.lang
var defaultFS embed.FS

// Manager handles application localization and language switching.
type Manager struct {
	mu           sync.RWMutex
	currentLang  string
	translations map[string]string
}

// NewManager initializes a localization manager.
func NewManager(defaultLang string) (*Manager, error) {
	m := &Manager{
		currentLang:  defaultLang,
		translations: make(map[string]string),
	}
	if err := m.Init(defaultLang); err != nil {
		return nil, err
	}
	return m, nil
}

// Init ensures default language files are deployed to disk and loads the requested language.
func (m *Manager) Init(langCode string) error {
	langDir := "lang"
	if errDir := os.MkdirAll(langDir, 0750); errDir != nil {
		return errDir
	}

	defaultKeys := make(map[string]string)
	var defaultKeyOrder []string
	defaultBytes, errReadEmbed := defaultFS.ReadFile("defaults/en.lang")
	if errReadEmbed != nil {
		return errReadEmbed
	}
	for _, line := range strings.Split(string(defaultBytes), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.TrimSpace(parts[1])
			defaultKeys[k] = v
			defaultKeyOrder = append(defaultKeyOrder, k)
		}
	}

	cleanLangCode := filepath.Base(filepath.Clean(langCode))
	targetPath := filepath.Clean(filepath.Join(langDir, cleanLangCode+".lang"))

	if _, errStat := os.Stat(filepath.Clean(targetPath)); os.IsNotExist(errStat) && cleanLangCode == "en" {
		if defaultBytes != nil {
			if errWrite := os.WriteFile(filepath.Clean(targetPath), defaultBytes, 0600); errWrite != nil {
				return errWrite
			}
		}
	}

	userKeys, fileExists, errLoad := loadUserTranslations(targetPath)
	if errLoad != nil {
		return errLoad
	}

	var missingAppend strings.Builder
	for _, k := range defaultKeyOrder {
		if _, exists := userKeys[k]; !exists {
			if missingAppend.Len() == 0 {
				missingAppend.WriteString("\n\n# ==============================================================================\n")
				missingAppend.WriteString("# UNTRANSLATED KEYS (Auto-added by system)\n")
				missingAppend.WriteString("# ==============================================================================\n")
			}
			missingAppend.WriteString(k)
			missingAppend.WriteByte('=')
			missingAppend.WriteString(defaultKeys[k])
			missingAppend.WriteByte('\n')
		}
	}

	if missingAppend.Len() > 0 && fileExists {
		if errAppend := appendMissingKeys(targetPath, missingAppend.String()); errAppend != nil {
			return errAppend
		}
	}

	merged := make(map[string]string, len(defaultKeys)+len(userKeys))
	for k, v := range defaultKeys {
		merged[k] = v
	}
	for k, v := range userKeys {
		merged[k] = v
	}

	m.mu.Lock()
	m.currentLang = langCode
	m.translations = merged
	m.mu.Unlock()
	return nil
}

func loadUserTranslations(targetPath string) (map[string]string, bool, error) {
	f, errOpen := os.Open(filepath.Clean(targetPath))
	if errOpen != nil {
		if os.IsNotExist(errOpen) {
			return make(map[string]string), false, nil
		}
		return nil, false, errOpen
	}
	defer f.Close()

	userKeys := make(map[string]string)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		trimmed := strings.TrimSpace(scanner.Text())
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.TrimSpace(parts[1])
			userKeys[k] = v
		}
	}
	if errScan := scanner.Err(); errScan != nil {
		return nil, true, errScan
	}
	return userKeys, true, nil
}

func appendMissingKeys(targetPath string, content string) error {
	appendFile, errAppend := os.OpenFile(filepath.Clean(targetPath), os.O_APPEND|os.O_WRONLY, 0600)
	if errAppend != nil {
		return errAppend
	}
	defer appendFile.Close()

	if _, errWrite := appendFile.WriteString(content); errWrite != nil {
		return errWrite
	}
	return nil
}

// SetLanguage switches active language code and reloads translation map.
func (m *Manager) SetLanguage(langCode string) error {
	return m.Init(langCode)
}

// GetLanguage returns the currently active language code.
func (m *Manager) GetLanguage() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.currentLang
}

// AppName and AppSubtitle define standard application branding used across UI banners and documents.
const (
	AppName     = "IMECA Tool"
	AppSubtitle = "Intrusion Modes & Effects Criticality Analysis"
)

// T returns the translated string for a key. If the key is missing from the active language file,
// it returns a notification that the language file needs to be updated with the missing key in brackets.
func (m *Manager) T(key string, args ...any) string {
	switch key {
	case "app_name":
		return AppName
	case "app_subtitle":
		return AppSubtitle
	}

	m.mu.RLock()
	val, exists := m.translations[key]
	m.mu.RUnlock()

	if !exists || strings.TrimSpace(val) == "" {
		return fmt.Sprintf("Please update language file ('%s')", key)
	}

	if len(args) > 0 {
		return fmt.Sprintf(val, args...)
	}
	return val
}
