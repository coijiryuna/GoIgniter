package system

import (
	"regexp"
	"strings"
)

// UserAgent parses and provides information about the client's user agent.
type UserAgent struct {
	userAgent string
	browser   string
	version   string
	platform  string
	mobile    string
	robot     string
	isMobile  bool
	isRobot   bool
	isBrowser bool
}

// NewUserAgent creates a new UserAgent from a user agent string.
func NewUserAgent(ua string) *UserAgent {
	ua = strings.TrimSpace(ua)
	u := &UserAgent{userAgent: ua}
	u.parse()
	return u
}

// NewUserAgentFromRequest creates a UserAgent from an HTTP request.
func NewUserAgentFromRequest(r interface{ Header() interface{ Get(string) string } }) *UserAgent {
	ua := r.Header().Get("User-Agent")
	return NewUserAgent(ua)
}

// parse parses the user agent string.
func (u *UserAgent) parse() {
	if u.userAgent == "" {
		return
	}

	ua := u.userAgent

	// Check for robots
	robots := map[string]string{
		"googlebot":     "Googlebot",
		"bingbot":       "Bingbot",
		"slurp":         "Yahoo! Slurp",
		"duckduckbot":   "DuckDuckBot",
		"baiduspider":   "Baiduspider",
		"yandexbot":     "YandexBot",
		"facebookexternalhit": "Facebook External Hit",
		"twitterbot":    "Twitterbot",
		"linkedinbot":   "LinkedInBot",
		"whatsapp":      "WhatsApp",
		"telegrambot":   "TelegramBot",
	}

	lowerUA := strings.ToLower(ua)
	for key, name := range robots {
		if strings.Contains(lowerUA, key) {
			u.robot = name
			u.isRobot = true
			return
		}
	}

	// Check for mobile
	mobilePatterns := []string{
		"iphone", "ipod", "ipad", "android", "blackberry",
		"windows phone", "opera mini", "mobile", "tablet",
	}
	for _, pattern := range mobilePatterns {
		if strings.Contains(lowerUA, pattern) {
			u.isMobile = true
			break
		}
	}

	// Detect platform
	platforms := map[string]string{
		"windows nt 10":  "Windows 10",
		"windows nt 6.3": "Windows 8.1",
		"windows nt 6.2": "Windows 8",
		"windows nt 6.1": "Windows 7",
		"windows nt 6.0": "Windows Vista",
		"windows nt 5.1": "Windows XP",
		"macintosh":      "Macintosh",
		"mac os x":       "Mac OS X",
		"linux":          "Linux",
		"android":        "Android",
		"iphone":         "iPhone",
		"ipad":           "iPad",
		"ipod":           "iPod",
	}

	for key, name := range platforms {
		if strings.Contains(lowerUA, key) {
			u.platform = name
			break
		}
	}

	// Detect browser
	browsers := []struct {
		pattern string
		name    string
	}{
		{"edg/", "Edge"},
		{"edge/", "Edge"},
		{"opr/", "Opera"},
		{"opera/", "Opera"},
		{"chrome/", "Chrome"},
		{"safari/", "Safari"},
		{"firefox/", "Firefox"},
		{"msie", "Internet Explorer"},
		{"trident/", "Internet Explorer"},
	}

	for _, b := range browsers {
		if strings.Contains(lowerUA, b.pattern) {
			u.browser = b.name
			u.isBrowser = true
			// Extract version
			u.version = extractVersion(ua, b.pattern)
			break
		}
	}

	// Special handling for mobile Safari
	if u.browser == "Safari" && u.isMobile {
		u.browser = "Mobile Safari"
	}
}

// extractVersion extracts version from user agent.
func extractVersion(ua, pattern string) string {
	lowerUA := strings.ToLower(ua)
	idx := strings.Index(lowerUA, pattern)
	if idx == -1 {
		return ""
	}

	start := idx + len(pattern)
	end := start
	for end < len(ua) && (isDigit(ua[end]) || ua[end] == '.') {
		end++
	}

	if end > start {
		return ua[start:end]
	}
	return ""
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// Browser returns the browser name.
func (u *UserAgent) Browser() string {
	return u.browser
}

// Version returns the browser version.
func (u *UserAgent) Version() string {
	return u.version
}

// Platform returns the platform/OS name.
func (u *UserAgent) Platform() string {
	return u.platform
}

// Mobile returns the mobile device name.
func (u *UserAgent) Mobile() string {
	return u.mobile
}

// Robot returns the robot name.
func (u *UserAgent) Robot() string {
	return u.robot
}

// IsMobile returns true if the client is a mobile device.
func (u *UserAgent) IsMobile() bool {
	return u.isMobile
}

// IsRobot returns true if the client is a robot/crawler.
func (u *UserAgent) IsRobot() bool {
	return u.isRobot
}

// IsBrowser returns true if the client is a browser.
func (u *UserAgent) IsBrowser() bool {
	return u.isBrowser
}

// IsUnknown returns true if the user agent could not be parsed.
func (u *UserAgent) IsUnknown() bool {
	return u.browser == "" && u.platform == "" && u.robot == ""
}

// String returns the raw user agent string.
func (u *UserAgent) String() string {
	return u.userAgent
}

// AcceptsLanguage checks if the user agent accepts a given language.
func (u *UserAgent) AcceptsLanguage(lang string) bool {
	// This would need the Accept-Language header, not just User-Agent
	return false
}

// ParseAcceptLanguage parses the Accept-Language header.
func ParseAcceptLanguage(header string) []string {
	if header == "" {
		return nil
	}

	parts := strings.Split(header, ",")
	languages := make([]string, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		// Remove quality value
		if idx := strings.Index(part, ";"); idx != -1 {
			part = part[:idx]
		}
		if part != "" {
			languages = append(languages, part)
		}
	}

	return languages
}

// PreferredLanguage returns the preferred language from Accept-Language header.
func PreferredLanguage(header string, supported []string) string {
	languages := ParseAcceptLanguage(header)
	if len(languages) == 0 {
		return ""
	}

	// Check if any supported language matches
	for _, lang := range languages {
		lang = strings.ToLower(strings.TrimSpace(lang))
		for _, sup := range supported {
			if strings.HasPrefix(lang, strings.ToLower(sup)) {
				return sup
			}
		}
	}

	// Return first supported language as fallback
	if len(supported) > 0 {
		return supported[0]
	}
	return ""
}

// DetectDeviceType returns "mobile", "tablet", or "desktop".
func DetectDeviceType(ua string) string {
	lowerUA := strings.ToLower(ua)

	tabletPatterns := []string{"ipad", "tablet", "kindle", "playbook"}
	for _, p := range tabletPatterns {
		if strings.Contains(lowerUA, p) {
			return "tablet"
		}
	}

	mobilePatterns := []string{"iphone", "ipod", "android", "blackberry", "windows phone", "mobile"}
	for _, p := range mobilePatterns {
		if strings.Contains(lowerUA, p) {
			return "mobile"
		}
	}

	return "desktop"
}

// IsMobileDevice checks if the user agent is a mobile device.
func IsMobileDevice(ua string) bool {
	return DetectDeviceType(ua) == "mobile"
}

// IsTabletDevice checks if the user agent is a tablet.
func IsTabletDevice(ua string) bool {
	return DetectDeviceType(ua) == "tablet"
}

// IsDesktopDevice checks if the user agent is a desktop.
func IsDesktopDevice(ua string) bool {
	return DetectDeviceType(ua) == "desktop"
}

// BrowserInfo contains parsed browser information.
type BrowserInfo struct {
	Name    string
	Version string
	Engine  string
}

// ParseBrowser extracts browser name and version.
func ParseBrowser(ua string) BrowserInfo {
	info := BrowserInfo{}
	lowerUA := strings.ToLower(ua)

	engines := map[string]string{
		"webkit":  "WebKit",
		"gecko":   "Gecko",
		"trident": "Trident",
		"presto":  "Presto",
	}

	for key, name := range engines {
		if strings.Contains(lowerUA, key) {
			info.Engine = name
			break
		}
	}

	browsers := []struct {
		pattern string
		name    string
	}{
		{"edg/", "Edge"},
		{"opr/", "Opera"},
		{"chrome/", "Chrome"},
		{"safari/", "Safari"},
		{"firefox/", "Firefox"},
	}

	for _, b := range browsers {
		if strings.Contains(lowerUA, b.pattern) {
			info.Name = b.name
			info.Version = extractVersion(ua, b.pattern)
			break
		}
	}

	return info
}

// RobotInfo contains parsed robot information.
type RobotInfo struct {
	Name    string
	Version string
}

// ParseRobot extracts robot name if the user agent is a bot.
func ParseRobot(ua string) *RobotInfo {
	lowerUA := strings.ToLower(ua)

	robots := map[string]string{
		"googlebot":   "Googlebot",
		"bingbot":     "Bingbot",
		"slurp":       "Yahoo! Slurp",
		"duckduckbot": "DuckDuckBot",
		"baiduspider": "Baiduspider",
		"yandexbot":   "YandexBot",
		"facebookexternalhit": "Facebook External Hit",
		"twitterbot":  "Twitterbot",
		"linkedinbot": "LinkedInBot",
		"whatsapp":    "WhatsApp",
		"telegrambot": "TelegramBot",
		"curl":        "cURL",
		"wget":        "Wget",
	}

	for key, name := range robots {
		if strings.Contains(lowerUA, key) {
			return &RobotInfo{Name: name}
		}
	}

	// Check for generic bot/crawler
	if strings.Contains(lowerUA, "bot") || strings.Contains(lowerUA, "crawler") || strings.Contains(lowerUA, "spider") {
		re := regexp.MustCompile(`(?i)(bot|crawler|spider)`)
		match := re.FindString(ua)
		if match != "" {
			return &RobotInfo{Name: match}
		}
	}

	return nil
}

// DefaultUserAgent is a convenience for parsing from request.
func DefaultUserAgent(r interface{ Header() interface{ Get(string) string } }) *UserAgent {
	return NewUserAgentFromRequest(r)
}