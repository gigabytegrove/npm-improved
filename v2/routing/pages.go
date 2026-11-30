package routing

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PageLibrary is a reusable logical asset inventory. Inline material is compiled
// into the immutable NGINX generation, so a deleted file, failed Admin process,
// or unavailable upstream cannot break an already accepted public response.
// The persistent upload/authorization workflow will own these logical records.
type PageLibrary struct {
	Pages   map[string]Page
	Errors  map[int]string
	Default DefaultSite
}
type DefaultSite struct {
	Code int
	Page string
}
type Page struct {
	Title, Message, Foreground, Accent, Background, Logo string
	HTML                                                 string // explicitly selected self-contained static HTML, never templated
}

const maxPageBytes = 64 << 10
const maxPageLibraryBytes = 512 << 10

var pageID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var errorCodes = []int{403, 404, 502, 503, 504}

const defaultLogo = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAxMjggMzgiIHJvbGU9ImltZyIgYXJpYS1sYWJlbD0iTlBNaSI+PGcgZmlsbD0ibm9uZSIgc3Ryb2tlPSIjMjAyQjM4IiBzdHJva2Utd2lkdGg9IjUuNSIgc3Ryb2tlLWxpbmVjYXA9InNxdWFyZSIgc3Ryb2tlLWxpbmVqb2luPSJyb3VuZCI+PHBhdGggZD0iTTcgMzFWN0wyOCAzMVY3Ii8+PHBhdGggZD0iTTQwIDMxVjdINTNRNjMgNyA2MyAxNVE2MyAyMyA1MyAyM0g0MCIvPjxwYXRoIGQ9Ik03NSAzMVY3TDg4IDIzTDEwMSA3VjMxIi8+PC9nPjxwYXRoIGQ9Ik0xMTUgMTdWMzEiIHN0cm9rZT0iIzA3NUJDOSIgc3Ryb2tlLXdpZHRoPSI1LjUiIHN0cm9rZS1saW5lY2FwPSJzcXVhcmUiLz48cmVjdCB4PSIxMTIuMjUiIHk9IjYiIHdpZHRoPSI1LjUiIGhlaWdodD0iNS41IiByeD0iMSIgZmlsbD0iIzA3NUJDOSIvPjwvc3ZnPg=="

// The built-in Default Site is derived directly from the approved Q-062 R9
// public landing page. No prototype navigation, sample status or scripts.
var publicPage = template.Must(template.New("public").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} — NPMi</title><style>
*{box-sizing:border-box}html{font-size:15px}body{margin:0;background:{{.Background}};color:{{.Foreground}};font:400 1rem/1.5 Inter,system-ui,sans-serif}.public-landing{width:min(100%,1080px);min-height:100dvh;margin:auto;padding:clamp(24px,6vw,76px);display:flex;flex-direction:column;justify-content:space-between;gap:48px}.public-brandline{display:flex;gap:16px;align-items:center;color:{{.Brandline}};font-size:13px}.public-brandline img{width:110px;max-height:64px;object-fit:contain}.public-brandline span{border-left:1px solid #CBD4DF;padding-left:16px}.public-layout{display:grid;grid-template-columns:minmax(0,1.5fr) minmax(0,1fr);align-items:center;gap:36px;padding:45px 0}.public-message .public-kicker{display:flex;align-items:center;gap:8px;font-size:14px;color:{{.Accent}};font-weight:600;margin-bottom:20px}.public-kicker span{height:8px;width:8px;border-radius:50%;background:{{.Accent}}}.public-message h1{font-size:clamp(38px,6vw,72px);font-weight:650;letter-spacing:-.045em;line-height:1.03;margin:0 0 24px;color:{{.Foreground}};overflow-wrap:anywhere}.public-message p{font-size:17px;line-height:1.65;color:{{.Secondary}};max-width:470px;overflow-wrap:anywhere}.public-message .public-contact{font-size:14px;margin-top:18px}.public-route svg{width:100%;height:auto;overflow:visible}.public-credit{border-top:1px solid #CBD4DF;padding-top:17px;font-size:12px;color:{{.Secondary}}}.public-credit span{padding:0 7px}@media(max-width:650px){.public-layout{grid-template-columns:1fr;gap:12px;padding:10px 0}.public-route{max-width:220px}.public-landing{gap:24px}.public-brandline{gap:10px}.public-brandline span{padding-left:10px}.public-message h1{font-size:42px}}
</style></head><body><main class="public-landing"><div class="public-brandline"><img alt="NPMi" src="{{.Logo}}"><span>Nginx Proxy Manager Improved</span></div><div class="public-layout"><div class="public-message"><p class="public-kicker"><span></span>{{.Kicker}}</p><h1>{{if .DefaultTitle}}You're in the<br>right place.{{else}}{{.Title}}{{end}}</h1><p>{{.Message}}</p><p class="public-contact">If you expected a website here, contact its administrator.</p></div><div aria-hidden="true" class="public-route"><svg viewBox="0 0 320 240" xmlns="http://www.w3.org/2000/svg"><g fill="none" stroke-linecap="round" stroke-linejoin="round"><path d="M22 120H95" stroke="{{.Accent}}" stroke-width="3"/><path d="M151 120H193Q208 120 208 104V55Q208 40 223 40H296M151 120H296M151 120H193Q208 120 208 136V185Q208 200 223 200H296" stroke="#A6B4C3" stroke-dasharray="5 7" stroke-width="2.5"/><circle cx="22" cy="120" fill="{{.Accent}}" r="7" stroke="{{.Accent}}"/><rect fill="#E6EFFA" height="56" rx="10" stroke="{{.Accent}}" stroke-width="2.5" width="56" x="95" y="92"/><path d="M111 120H135M127 112L135 120L127 128" stroke="{{.Accent}}" stroke-width="2.5"/><circle cx="296" cy="40" fill="{{.Background}}" r="7" stroke="#A6B4C3" stroke-width="2"/><circle cx="296" cy="120" fill="{{.Background}}" r="7" stroke="#A6B4C3" stroke-width="2"/><circle cx="296" cy="200" fill="{{.Background}}" r="7" stroke="#A6B4C3" stroke-width="2"/></g></svg></div></div><div class="public-credit">Powered by NPMi <span>·</span> A Gigabyte Grove project</div></main></body></html>`))

type pageView struct {
	Title, Message, Kicker                               string
	DefaultTitle                                         bool
	Foreground, Accent, Background, Secondary, Brandline template.CSS
	Logo                                                 template.URL
}

func pageText(s string, n int) bool {
	if len(s) > n || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r == 0 || (r < 32 && r != '\n' && r != '\r' && r != '\t') || r == 127 {
			return false
		}
	}
	return true
}
func luminance(s string) float64 {
	var c [3]float64
	for i := range c {
		v, _ := strconv.ParseUint(s[1+i*2:3+i*2], 16, 8)
		x := float64(v) / 255
		if x <= .04045 {
			c[i] = x / 12.92
		} else {
			c[i] = math.Pow((x+.055)/1.055, 2.4)
		}
	}
	return .2126*c[0] + .7152*c[1] + .0722*c[2]
}
func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}
func logoURL(s string) (template.URL, error) {
	if s == "" {
		return template.URL(defaultLogo), nil
	}
	if len(s) > maxPageBytes {
		return "", fmt.Errorf("logo exceeds page limit")
	}
	prefix, raw, ok := strings.Cut(s, ",")
	if !ok || (prefix != "data:image/png;base64" && prefix != "data:image/jpeg;base64") {
		return "", fmt.Errorf("logo requires PNG or JPEG data")
	}
	b, err := base64.StdEncoding.Strict().DecodeString(raw)
	if err != nil {
		return "", fmt.Errorf("invalid logo encoding")
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || prefix != "data:image/"+format+";base64" || info.Width < 1 || info.Height < 1 || info.Width > 4096 || info.Height > 4096 {
		return "", fmt.Errorf("invalid logo image")
	}
	return template.URL(prefix + "," + base64.StdEncoding.EncodeToString(b)), nil
}
func builtIn(code int, defaultSite bool) (title, message, kicker string) {
	if defaultSite {
		return "You're in the right place.", "This server is online, but no website has been configured for this hostname yet.", "Default website"
	}
	switch code {
	case 403:
		return "Access denied.", "This request is not permitted by the site's access policy.", "403 Forbidden"
	case 404:
		return "Website not found.", "The requested hostname or resource is unavailable.", "404 Not Found"
	case 502:
		return "Upstream unavailable.", "The server could not obtain a valid response from the upstream application.", "502 Bad Gateway"
	case 503:
		return "Temporarily unavailable.", "No eligible upstream is available at the moment. Please try again later.", "503 Service Unavailable"
	case 504:
		return "Upstream timed out.", "The upstream application did not respond within the configured time limit.", "504 Gateway Timeout"
	default:
		return "Website unavailable.", "The requested website is unavailable.", "Service unavailable"
	}
}
func pageBody(p Page, code int, defaultSite bool) (string, error) {
	if p.HTML != "" {
		if p.Title != "" || p.Message != "" || p.Foreground != "" || p.Accent != "" || p.Background != "" || p.Logo != "" || !pageText(p.HTML, maxPageBytes) {
			return "", fmt.Errorf("invalid or mixed static HTML page")
		}
		return p.HTML, nil
	}
	if !pageText(p.Title, 256) || !pageText(p.Message, 4096) {
		return "", fmt.Errorf("invalid page text")
	}
	title, message, kicker := builtIn(code, defaultSite)
	defaultTitle := defaultSite && p.Title == ""
	if p.Title != "" {
		title = p.Title
	}
	if p.Message != "" {
		message = p.Message
	}
	fg, accent, bg := p.Foreground, p.Accent, p.Background
	if fg == "" {
		fg = "#202B38"
	}
	if accent == "" {
		accent = "#075BC9"
	}
	if bg == "" {
		bg = "#F7F9FC"
	}
	for _, v := range []string{fg, accent, bg} {
		if !hexColor.MatchString(v) {
			return "", fmt.Errorf("invalid page color")
		}
	}
	if contrast(fg, bg) < 4.5 || contrast(accent, bg) < 4.5 {
		return "", fmt.Errorf("page colors fail text contrast")
	}
	logo, err := logoURL(p.Logo)
	if err != nil {
		return "", err
	}
	secondary, brandline := fg, fg
	if p.Foreground == "" && p.Background == "" {
		secondary = "#46566A"
		brandline = "#4A596B"
	}
	var b bytes.Buffer
	if err = publicPage.Execute(&b, pageView{Title: title, Message: message, Kicker: kicker, DefaultTitle: defaultTitle, Foreground: template.CSS(fg), Accent: template.CSS(accent), Background: template.CSS(bg), Secondary: template.CSS(secondary), Brandline: template.CSS(brandline), Logo: logo}); err != nil {
		return "", err
	}
	if b.Len() > maxPageBytes {
		return "", fmt.Errorf("rendered page exceeds size limit")
	}
	return b.String(), nil
}

// geo values are static strings, not NGINX complex values. Splitting literal
// UTF-8 into bounded tokens avoids NGINX's configuration-token size limit and
// prevents uploaded dollar signs, quotes or directives from being interpreted.
// The only evaluated variables in return bodies are generated internal names.
type pageCompiler struct {
	library PageLibrary
	globals strings.Builder
	bodies  map[[32]byte]string
	bytes   int
}

func nginxLiteral(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s) + `"`
}
func newPageCompiler(lib PageLibrary) (*pageCompiler, error) {
	p := &pageCompiler{library: lib, bodies: map[[32]byte]string{}}
	if len(lib.Pages) > 128 {
		return nil, fmt.Errorf("too many public pages")
	}
	ids := make([]string, 0, len(lib.Pages))
	for id := range lib.Pages {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !pageID.MatchString(id) {
			return nil, fmt.Errorf("invalid page reference")
		}
		if _, err := pageBody(lib.Pages[id], 404, false); err != nil {
			return nil, fmt.Errorf("page %s: %w", id, err)
		}
	}
	if err := p.validateSelections(lib.Errors); err != nil {
		return nil, err
	}
	if lib.Default.Page != "" {
		if _, ok := lib.Pages[lib.Default.Page]; !ok {
			return nil, fmt.Errorf("default page reference missing")
		}
	}
	switch lib.Default.Code {
	case 0, 200, 403, 404:
	default:
		return nil, fmt.Errorf("invalid default-site status")
	}
	return p, nil
}
func (p *pageCompiler) validateSelections(selections map[int]string) error {
	for code, id := range selections {
		valid := false
		for _, v := range errorCodes {
			if v == code {
				valid = true
				break
			}
		}
		if !valid || id == "" {
			return fmt.Errorf("invalid error-page selection")
		}
		if _, ok := p.library.Pages[id]; !ok {
			return fmt.Errorf("missing error-page reference %s", id)
		}
	}
	return nil
}
func (p *pageCompiler) body(id string, code int, defaultSite bool) (string, error) {
	v := Page{}
	if id != "" {
		v = p.library.Pages[id]
	}
	body, err := pageBody(v, code, defaultSite)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(body))
	if s, ok := p.bodies[hash]; ok {
		return s, nil
	}
	p.bytes += len(body)
	if p.bytes > maxPageLibraryBytes {
		return "", fmt.Errorf("effective public page library exceeds size limit")
	}
	var result strings.Builder
	for i, n := 0, 0; i < len(body); n++ {
		j := i + 1400
		if j > len(body) {
			j = len(body)
		}
		for j < len(body) && !utf8.RuneStart(body[j]) {
			j--
		}
		name := fmt.Sprintf("npmi_page_%d_%d", len(p.bodies), n)
		fmt.Fprintf(&p.globals, " geo $%s { default %s; }\n", name, nginxLiteral(body[i:j]))
		fmt.Fprintf(&result, "${%s}", name)
		i = j
	}
	s := result.String()
	p.bodies[hash] = s
	return s, nil
}

const pageHeaders = `default_type text/html; charset utf-8; add_header Content-Security-Policy "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'" always; add_header X-Content-Type-Options nosniff always; add_header X-Frame-Options DENY always; add_header Referrer-Policy no-referrer always; add_header Cache-Control no-store always; `

func (p *pageCompiler) errorLocations(overrides map[int]string) (string, error) {
	if err := p.validateSelections(overrides); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, code := range errorCodes {
		id := overrides[code]
		if id == "" {
			id = p.library.Errors[code]
		}
		body, err := p.body(id, code, false)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "  error_page %d = @npmi_error_%d; location @npmi_error_%d { %sreturn %d %s; }\n", code, code, code, pageHeaders, code, nginxLiteral(body))
	}
	return b.String(), nil
}
func (p *pageCompiler) defaultResponse() (string, error) {
	code := p.library.Default.Code
	if code == 0 {
		code = 404
	}
	body, err := p.body(p.library.Default.Page, code, true)
	if err != nil {
		return "", err
	}
	// Default Site must not inherit a 404 error template: its identity and body
	// are distinct from explicit 404 hosts even if the selected status is 404.
	return fmt.Sprintf(" location / { %sreturn %d %s; }", pageHeaders, code, nginxLiteral(body)), nil
}
