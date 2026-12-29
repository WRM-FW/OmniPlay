package app

import (
	"douyin/internal/dy"
	"encoding/json"
	"errors"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Manual browser Cookie paste login for Douyin desktop (#1091).
// Supports raw Cookie headers, multiline headers, Copy as cURL, and Cookie-Editor JSON exports.
// Validates via dy.Client.CheckLogin before persisting and never logs raw cookie values.

var (
	dyPasteCheckLoginFn      = func(c *dy.Client, cs []dy.Cookie) (bool, error) { return c.CheckLogin(cs) }
	dyPasteReadClipboardFn   = func() string { return mygo.Clipboard.ReadText() }
	dyPasteWriteWebCookiesFn = func(a *app, session string, cs []mygo.Cookie) error {
		if a == nil || a.win == nil || !mygo.WebViewAvailable() {
			return nil
		}
		return replaceDouyinWebLogin(douyinSession(session), cs)
	}
)

// replaceDouyinWebLogin puts cs, a login from elsewhere, in the page of s in
// place of the one it holds. That one goes first: WebKit keeps an HttpOnly
// cookie over one without the mark, and a pasted login has none. A login left
// in the page comes back over the new one in cookies.json at the next read
// through the page (dy.Client.SyncCookies), or, being over, has the next
// launch sign the new one out (#1590).
func replaceDouyinWebLogin(s *mygo.Session, cs []mygo.Cookie) error {
	held, err := readDouyinWebCookies(s)
	if err != nil {
		return err
	}
	for _, ck := range held {
		if !douyinWriteCookie(ck.Name) {
			continue
		}
		if err := deleteOverseasCookie(s.Cookies, ck); err != nil {
			return err
		}
	}
	return writeWebCookies(s, cs)
}

type dyPasteSessionState struct {
	open, inLogin, newAccount, busy bool
	draft, errText                  string
	box                             ui.Handle
}

func (st *dyPasteSessionState) wipe() { *st = dyPasteSessionState{} }

func (a *app) dyPasteState() *dyPasteSessionState { return &a.dyPaste }

func (a *app) dyPasteInLoginActive() bool { return a.dyPaste.inLogin }

func (a *app) clearDyPasteInLogin() {
	if a.dyPasteInLoginActive() {
		a.dyPasteState().wipe()
	}
}

func (a *app) enterDyPasteInLogin() {
	st := a.dyPasteState()
	st.inLogin, st.open, st.newAccount, st.busy, st.errText = true, false, false, false, ""
	a.loginGen++
	a.web.layout, a.login.verify = false, false
}

func (a *app) leaveDyPasteInLogin() {
	a.dyPasteState().wipe()
	if a.loginOpen {
		a.reloadLogin()
	}
}

func (a *app) openDyPasteDialog() {
	if a.accountBusy() {
		return
	}
	st := a.dyPasteState()
	st.wipe()
	st.open = true
	st.newAccount = a.signedIn || a.me.ID != "" || len(a.accounts.List) > 0
}

type dyPasteJSONCookie struct {
	Name           string  `json:"name"`
	Value          string  `json:"value"`
	Domain         string  `json:"domain"`
	Path           string  `json:"path"`
	ExpirationDate float64 `json:"expirationDate"`
	Expires        float64 `json:"expires"`
	Secure         bool    `json:"secure"`
	HTTPOnly       bool    `json:"httpOnly"`
}

func isDouyinCookieDomain(domain string) bool {
	d := strings.TrimPrefix(strings.TrimSpace(strings.ToLower(domain)), ".")
	return d == "" || d == "douyin.com" || strings.HasSuffix(d, ".douyin.com")
}

func validCookieTokenName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if ch := name[i]; ch <= 0x20 || ch >= 0x7f || ch == ';' || ch == '=' || ch == ',' {
			return false
		}
	}
	return true
}

func parseDouyinJSONCookies(items []dyPasteJSONCookie) []dy.Cookie {
	var out []dy.Cookie
	seen := map[string]int{}
	for _, it := range items {
		name := strings.TrimSpace(it.Name)
		if !validCookieTokenName(name) || !isDouyinCookieDomain(it.Domain) {
			continue
		}
		domain := firstNonEmptyStr(strings.TrimSpace(it.Domain), ".douyin.com")
		path := firstNonEmptyStr(strings.TrimSpace(it.Path), "/")
		var exp int64
		if it.ExpirationDate > 0 {
			exp = int64(it.ExpirationDate)
		} else if it.Expires > 0 {
			exp = int64(it.Expires)
		}
		ck := dy.Cookie{Name: name, Value: strings.TrimSpace(it.Value), Domain: domain, Path: path, Expires: exp, Secure: it.Secure, HTTPOnly: it.HTTPOnly}
		key := name + "\x00" + strings.ToLower(domain) + "\x00" + path
		if idx, ok := seen[key]; ok {
			out[idx] = ck
		} else {
			seen[key] = len(out)
			out = append(out, ck)
		}
	}
	return out
}

func looksLikeHTTPHeaderLine(line string) bool {
	for _, p := range []string{"GET ", "POST ", "PUT ", "HEAD ", "OPTIONS ", "DELETE "} {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	colon := strings.IndexByte(line, ':')
	if colon <= 0 {
		return false
	}
	if eq := strings.IndexByte(line, '='); eq >= 0 && eq < colon {
		return false
	}
	for i := 0; i < colon; i++ {
		ch := line[i]
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_') {
			return false
		}
	}
	return true
}

func extractDouyinRawHeader(s string) string {
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "curl ") || strings.HasPrefix(low, "curl.exe ") || strings.HasPrefix(low, "fetch(") || strings.HasPrefix(low, "await fetch(") {
		return cookieFromInput(s)
	}
	if strings.ContainsAny(s, "\r\n") {
		var found []string
		inCookie := false
		for _, line := range strings.Split(s, "\n") {
			l := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
			if l == "" {
				inCookie = false
				continue
			}
			if len(l) >= 7 && strings.EqualFold(l[:7], "cookie:") {
				inCookie = true
				if v := strings.TrimSpace(l[7:]); v != "" {
					found = append(found, v)
				}
				continue
			}
			if inCookie {
				if looksLikeHTTPHeaderLine(l) {
					inCookie = false
					continue
				}
				found = append(found, l)
			}
		}
		if len(found) > 0 {
			return strings.Join(found, "; ")
		}
	}
	flat := strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s))
	if len(flat) >= 7 && strings.EqualFold(flat[:7], "cookie:") {
		flat = strings.TrimSpace(flat[7:])
	}
	return flat
}

func parseDouyinHeaderCookies(header string) []dy.Cookie {
	var out []dy.Cookie
	seen := map[string]int{}
	for _, seg := range strings.Split(header, ";") {
		name, val, ok := strings.Cut(strings.TrimSpace(seg), "=")
		name, val = strings.TrimSpace(name), strings.TrimSpace(val)
		if !ok || !validCookieTokenName(name) || strings.ContainsAny(val, "\r\n") {
			continue
		}
		ck := dy.Cookie{Name: name, Value: val, Domain: ".douyin.com", Path: "/"}
		if idx, exists := seen[name]; exists {
			out[idx] = ck
		} else {
			seen[name] = len(out)
			out = append(out, ck)
		}
	}
	return out
}

// parseDouyinPastedCookies parses a raw Cookie header string or JSON cookie export array into dy.Cookie entries.
func parseDouyinPastedCookies(raw string) ([]dy.Cookie, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("请先粘贴抖音 Cookie 内容")
	}
	var cs []dy.Cookie
	switch {
	case strings.HasPrefix(s, "["):
		var items []dyPasteJSONCookie
		if json.Unmarshal([]byte(s), &items) != nil {
			return nil, errors.New("JSON Cookie 格式无效，请检查后重新粘贴")
		}
		cs = parseDouyinJSONCookies(items)
	case strings.HasPrefix(s, "{"):
		var wrap struct {
			Cookies []dyPasteJSONCookie `json:"cookies"`
		}
		if json.Unmarshal([]byte(s), &wrap) != nil || wrap.Cookies == nil {
			return nil, errors.New("JSON Cookie 格式无效，请检查后重新粘贴")
		}
		cs = parseDouyinJSONCookies(wrap.Cookies)
	default:
		cs = parseDouyinHeaderCookies(extractDouyinRawHeader(s))
	}
	if len(cs) == 0 {
		return nil, errors.New("未能解析出有效的抖音 Cookie，请粘贴浏览器 Cookie 请求头或 JSON 数组")
	}
	if !dy.LoggedIn(cs) {
		return nil, errors.New("Cookie 中缺少 sessionid，请复制已登录抖音网页版的完整 Cookie")
	}
	return cs, nil
}

func dyToMygoCookies(cs []dy.Cookie) []mygo.Cookie {
	out := make([]mygo.Cookie, 0, len(cs))
	for _, ck := range cs {
		if !isDouyinCookieDomain(ck.Domain) {
			continue
		}
		var exp time.Time
		if ck.Expires > 0 {
			exp = time.Unix(ck.Expires, 0)
		}
		out = append(out, mygo.Cookie{
			Name: ck.Name, Value: ck.Value, Domain: firstNonEmptyStr(strings.TrimSpace(ck.Domain), ".douyin.com"),
			Path: firstNonEmptyStr(strings.TrimSpace(ck.Path), "/"), Expires: exp, Secure: ck.Secure, HTTPOnly: ck.HTTPOnly,
		})
	}
	return out
}

func (a *app) submitDyPasteSession(raw string) {
	st := a.dyPasteState()
	if st.busy {
		return
	}
	cs, err := parseDouyinPastedCookies(raw)
	if err != nil {
		st.errText = err.Error()
		return
	}
	if a.c == nil {
		st.errText = "抖音客户端未就绪"
		return
	}
	st.busy, st.errText = true, ""
	inLogin, newAccount, gen, client := st.inLogin, st.newAccount, a.acctGen, a.c
	targetSession := a.accounts.Current
	if newAccount {
		targetSession = a.accounts.NewSession()
	}
	webCookies := dyToMygoCookies(cs)

	go func() {
		fail := func(msg string) {
			a.post(func() {
				cur := a.dyPasteState()
				cur.busy, cur.errText = false, msg
			})
		}
		ok, checkErr := dyPasteCheckLoginFn(client, cs)
		if checkErr != nil {
			log.Printf("dy: manual cookie check failed (%s)", authFailure(checkErr))
			if errors.Is(checkErr, dy.ErrVerify) {
				fail("抖音要求先完成安全验证，请先在浏览器刷新抖音页面后再复制 Cookie")
			} else {
				fail("验证 Cookie 失败，请检查网络后重试")
			}
			return
		}
		if !ok {
			fail("Cookie 无效或已过期，请确认已在浏览器登录抖音后重新复制")
			return
		}
		if err := client.UseLogin(cs); err != nil {
			log.Printf("dy: manual cookie save failed (%T)", err)
			fail("保存 Cookie 失败，请稍后重试")
			return
		}
		if err := dyPasteWriteWebCookiesFn(a, targetSession, webCookies); err != nil {
			log.Printf("dy: manual cookie web sync failed (%T)", err)
		}
		a.post(func() {
			cur := a.dyPasteState()
			if a.acctGen != gen {
				cur.busy = false
				return
			}
			if newAccount {
				a.enterSession(targetSession)
			}
			cur.wipe()
			if inLogin || a.loginOpen {
				a.loginOpen, a.web.layout, a.login = false, false, login{}
			}
			a.acctBack, a.signedIn, a.toast = nil, true, "已通过 Cookie 登录"
			dmLoginChanged(a)
			a.loadAccount()
			go a.c.RefreshGuard()
		})
	}()
}

// cookieFromInput and its helpers parse a pasted Cookie in the formats a
// browser offers: raw header, Copy as cURL / fetch / PowerShell,
// Cookie-Editor JSON, Netscape cookies.txt and DevTools TSV. They lived in
// the removed plugin mode, whose paste-login shared them with Douyin's.

func isValidCookieToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			continue
		}
		switch ch {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		default:
			return false
		}
	}
	return true
}

func parseCookieHeaderPairs(cookieHeader string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(cookieHeader, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(part[:eq])
		v := strings.TrimSpace(part[eq+1:])
		if !isValidCookieToken(k) || v == "" || strings.ContainsAny(v, "\r\n") {
			continue
		}
		if _, exists := out[k]; !exists {
			out[k] = v
		}
	}
	return out
}

var (
	curlCookieFlagStartRe = regexp.MustCompile(`(?i)(?:^|[\s])(-b|--cookie|-H|--header)(?:=|\s+)`)
	psSystemNetCookieRe   = regexp.MustCompile(`(?i)New-Object\s+System\.Net\.Cookie\s*\(\s*`)
	psHeaderCookieKeyRe   = regexp.MustCompile(`(?i)(?:["']cookie["']|\bcookie)\s*=\s*`)
)

// unescapeWindowsCmdCurl flattens ^ line continuations and restores Windows
// cmd caret escapes (^", ^%, ^!, ^&, ^;, ^=, ^|, ^<, ^>, ^(, ^), ^^) in a
// single left-to-right pass while keeping ^\^" / \^" as \" so the quote
// scanner recognizes escaped interior quotes instead of truncating early.
func unescapeWindowsCmdCurl(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '^' {
			// Line continuation: ^ [spaces/tabs] (\r\n | \n)
			j := i + 1
			for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t') {
				j++
			}
			if j < len(raw) && raw[j] == '\r' && j+1 < len(raw) && raw[j+1] == '\n' {
				b.WriteByte(' ')
				i = j + 1
				continue
			}
			if j < len(raw) && raw[j] == '\n' {
				b.WriteByte(' ')
				i = j
				continue
			}
			if i+3 < len(raw) && raw[i+1] == '\\' && raw[i+2] == '^' && raw[i+3] == '"' {
				b.WriteString(`\"`)
				i += 3
				continue
			}
			if i+1 < len(raw) {
				switch raw[i+1] {
				case '"', '%', '!', '&', ';', '=', '|', '<', '>', '(', ')', '^':
					b.WriteByte(raw[i+1])
					i++
					continue
				}
			}
		}
		b.WriteByte(raw[i])
	}
	return b.String()
}

// readShellArg reads one shell argument starting at start, handling POSIX
// single quotes ('...'), ANSI-C quotes ($'...'), double quotes ("..." with
// backslash escapes), concatenated adjacent segments ('foo'\”bar'), and
// unquoted tokens.
func readShellArg(s string, start int) (val string, next int) {
	i := start
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) {
		return "", i
	}
	var b strings.Builder
	matched := false
	for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '\n' {
		if s[i] == '$' && i+1 < len(s) && s[i+1] == '\'' {
			matched = true
			i += 2
			for i < len(s) {
				ch := s[i]
				i++
				if ch == '\\' && i < len(s) {
					esc := s[i]
					i++
					switch esc {
					case 'n':
						b.WriteByte('\n')
					case 'r':
						b.WriteByte('\r')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(esc)
					}
					continue
				}
				if ch == '\'' {
					break
				}
				b.WriteByte(ch)
			}
			continue
		}
		if s[i] == '\'' {
			matched = true
			i++
			for i < len(s) && s[i] != '\'' {
				b.WriteByte(s[i])
				i++
			}
			if i < len(s) && s[i] == '\'' {
				i++
			}
			continue
		}
		if s[i] == '"' {
			matched = true
			i++
			for i < len(s) {
				ch := s[i]
				i++
				if ch == '\\' && i < len(s) {
					esc := s[i]
					i++
					if esc == '"' || esc == '\\' || esc == '$' || esc == '`' {
						b.WriteByte(esc)
					} else {
						b.WriteByte('\\')
						b.WriteByte(esc)
					}
					continue
				}
				if ch == '"' {
					break
				}
				b.WriteByte(ch)
			}
			continue
		}
		if s[i] == '\\' && i+1 < len(s) {
			matched = true
			b.WriteByte(s[i+1])
			i += 2
			continue
		}
		if matched {
			break
		}
		for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '\n' && s[i] != '\'' && s[i] != '"' && s[i] != '\\' {
			b.WriteByte(s[i])
			i++
		}
		matched = true
	}
	return b.String(), i
}

// extractCurlCookie parses bash and Windows cmd Copy as cURL commands,
// including ^-escaped cmd syntax, $'...' ANSI-C strings, escaped interior
// quotes, and both -b/--cookie and -H/--header "cookie: ..." flags.
func extractCurlCookie(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	isCmd := strings.Contains(raw, `^"`) ||
		strings.Contains(raw, "^\r\n") ||
		strings.Contains(raw, "^\n") ||
		strings.HasPrefix(low, "curl.exe ")
	flat := raw
	if isCmd {
		flat = unescapeWindowsCmdCurl(flat)
	}
	flat = strings.ReplaceAll(flat, "\\\r\n", " ")
	flat = strings.ReplaceAll(flat, "\\\n", " ")

	var parts []string
	pos := 0
	for pos < len(flat) {
		loc := curlCookieFlagStartRe.FindStringSubmatchIndex(flat[pos:])
		if loc == nil {
			break
		}
		flag := strings.ToLower(flat[pos+loc[2] : pos+loc[3]])
		argStart := pos + loc[1]
		arg, next := readShellArg(flat, argStart)
		if next <= pos {
			pos = argStart
		} else {
			pos = next
		}
		v := strings.TrimSpace(arg)
		if v == "" {
			continue
		}
		if flag == "-b" || flag == "--cookie" {
			parts = append(parts, v)
		} else if len(v) >= len("cookie:") && strings.EqualFold(v[:len("cookie:")], "cookie:") {
			if cv := strings.TrimSpace(v[len("cookie:"):]); cv != "" {
				parts = append(parts, cv)
			}
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "; ")
	}
	for _, line := range strings.Split(flat, "\n") {
		l := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if idx := strings.Index(strings.ToLower(l), "cookie:"); idx >= 0 {
			val := strings.TrimSpace(l[idx+len("cookie:"):])
			val = strings.TrimRight(val, `\"'^ `)
			val = strings.TrimLeft(val, `"' `)
			if val != "" {
				return val
			}
		}
	}
	return ""
}

func readPowerShellQuoted(s string, start int) (val string, next int, ok bool) {
	i := start
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) || (s[i] != '"' && s[i] != '\'') {
		return "", start, false
	}
	quote := s[i]
	i++
	var b strings.Builder
	for i < len(s) {
		ch := s[i]
		i++
		if quote == '"' && ch == '`' && i < len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		if quote == '\'' && ch == '\'' && i < len(s) && s[i] == '\'' {
			b.WriteByte('\'')
			i++
			continue
		}
		if ch == quote {
			return strings.TrimSpace(b.String()), i, true
		}
		b.WriteByte(ch)
	}
	return "", start, false
}

// extractPowerShellCookie parses Chrome/Edge Windows "Copy as PowerShell"
// scripts, reading either System.Net.Cookie(...) additions or a "cookie"="..."
// header inside -Headers @{ ... }.
func extractPowerShellCookie(s string) string {
	var items []cookieJSONItem
	pos := 0
	for pos < len(s) {
		loc := psSystemNetCookieRe.FindStringIndex(s[pos:])
		if loc == nil {
			break
		}
		i := pos + loc[1]
		name, next, ok := readPowerShellQuoted(s, i)
		if !ok {
			pos = i
			continue
		}
		j := next
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j >= len(s) || s[j] != ',' {
			pos = next
			continue
		}
		val, next2, ok2 := readPowerShellQuoted(s, j+1)
		if !ok2 {
			pos = j + 1
			continue
		}
		pos = next2
		if isValidCookieToken(name) && val != "" {
			items = append(items, cookieJSONItem{Name: name, Value: val})
		}
	}
	if len(items) > 0 {
		return joinOrderedCookiePairs(items)
	}
	if loc := psHeaderCookieKeyRe.FindStringIndex(s); loc != nil {
		if val, _, ok := readPowerShellQuoted(s, loc[1]); ok && val != "" {
			return val
		}
	}
	return ""
}

// extractMultilineHeaderCookie finds a Cookie header inside a pasted multi-line
// HTTP request header block (either "cookie: k=v; ..." or Chrome DevTools
// two-line copy "cookie\nk=v; ...").
func extractMultilineHeaderCookie(s string) string {
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(strings.TrimRight(lines[i], "\r"))
		if len(line) >= len("cookie:") && strings.EqualFold(line[:len("cookie:")], "cookie:") {
			rest := strings.TrimSpace(line[len("cookie:"):])
			if rest != "" {
				return rest
			}
			if i+1 < len(lines) {
				next := strings.TrimSpace(strings.TrimRight(lines[i+1], "\r"))
				if strings.Contains(next, "=") {
					return next
				}
			}
		}
		if strings.EqualFold(line, "cookie") && i+1 < len(lines) {
			next := strings.TrimSpace(strings.TrimRight(lines[i+1], "\r"))
			if strings.Contains(next, "=") {
				return next
			}
		}
	}
	return ""
}

// parseDevToolsCookiesTSV parses rows copied directly from Chrome/Edge
// DevTools Application -> Cookies (Name\tValue\tDomain\tPath...).
func parseDevToolsCookiesTSV(s string) (string, bool) {
	if !strings.Contains(s, "\t") {
		return "", false
	}
	var items []cookieJSONItem
	for _, rawLine := range strings.Split(s, "\n") {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		// Netscape cookies.txt has TRUE/FALSE flags in columns 1 and 3.
		if len(fields) >= 7 &&
			(strings.EqualFold(strings.TrimSpace(fields[1]), "true") || strings.EqualFold(strings.TrimSpace(fields[1]), "false")) &&
			(strings.EqualFold(strings.TrimSpace(fields[3]), "true") || strings.EqualFold(strings.TrimSpace(fields[3]), "false")) &&
			strings.HasPrefix(strings.TrimSpace(fields[2]), "/") {
			return "", false
		}
		name := strings.TrimSpace(fields[0])
		val := strings.TrimSpace(fields[1])
		if !isValidCookieToken(name) || val == "" {
			continue
		}
		if strings.EqualFold(name, "name") && strings.EqualFold(val, "value") {
			continue
		}
		if len(fields) >= 4 {
			dom := strings.TrimSpace(fields[2])
			path := strings.TrimSpace(fields[3])
			if !strings.HasPrefix(path, "/") || (!strings.Contains(dom, ".") && !strings.EqualFold(dom, "localhost")) {
				continue
			}
		} else if len(fields) != 2 || strings.HasPrefix(strings.ToLower(val), "http://") || strings.HasPrefix(strings.ToLower(val), "https://") {
			continue
		}
		items = append(items, cookieJSONItem{Name: name, Value: val})
	}
	if len(items) == 0 {
		return "", false
	}
	return joinOrderedCookiePairs(items), true
}

var (
	fetchCookieKeyRe = regexp.MustCompile(`(?i)(?:["']cookie["']|\bcookie)\s*:\s*`)
)

type cookieJSONItem struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func joinOrderedCookiePairs(items []cookieJSONItem) string {
	order := make([]string, 0, len(items))
	vals := make(map[string]string, len(items))
	for _, it := range items {
		name := strings.TrimSpace(it.Name)
		val := strings.TrimSpace(it.Value)
		if name == "" {
			continue
		}
		if _, exists := vals[name]; !exists {
			order = append(order, name)
		}
		vals[name] = val
	}
	if len(order) == 0 {
		return ""
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		parts = append(parts, name+"="+vals[name])
	}
	return strings.Join(parts, "; ")
}

func extractFetchCookie(s string) string {
	loc := fetchCookieKeyRe.FindStringIndex(s)
	if loc == nil || loc[1] >= len(s) {
		return ""
	}
	rest := s[loc[1]:]
	quote := rest[0]
	if quote != '"' && quote != '\'' {
		return ""
	}
	var b strings.Builder
	escaped := false
	for i := 1; i < len(rest); i++ {
		ch := rest[i]
		if escaped {
			switch ch {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(ch)
			}
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == quote {
			return strings.TrimSpace(b.String())
		}
		b.WriteByte(ch)
	}
	return ""
}

func parseNetscapeCookies(s string, nowUnix int64) (string, bool) {
	low := strings.ToLower(s)
	recognized := strings.Contains(low, "netscape http cookie") ||
		strings.Contains(low, "http cookie file") ||
		strings.Contains(low, "#httponly_")
	var items []cookieJSONItem
	for _, rawLine := range strings.Split(s, "\n") {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" {
			continue
		}
		if len(line) >= len("#httponly_") && strings.EqualFold(line[:len("#httponly_")], "#httponly_") {
			line = line[len("#httponly_"):]
			recognized = true
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 7 {
			continue
		}
		// Netscape cookies.txt columns 1 and 3 are always TRUE/FALSE; avoid
		// misreading Chrome DevTools Application->Cookies TSV rows as Netscape.
		flag1 := strings.TrimSpace(fields[1])
		flag3 := strings.TrimSpace(fields[3])
		if (!strings.EqualFold(flag1, "true") && !strings.EqualFold(flag1, "false")) ||
			(!strings.EqualFold(flag3, "true") && !strings.EqualFold(flag3, "false")) {
			continue
		}
		recognized = true
		if expStr := strings.TrimSpace(fields[4]); expStr != "" {
			if expFloat, err := strconv.ParseFloat(expStr, 64); err == nil {
				exp := int64(expFloat)
				if exp > 0 && exp <= nowUnix {
					continue
				}
			}
		}
		name := strings.TrimSpace(fields[5])
		val := strings.TrimSpace(strings.Join(fields[6:], "\t"))
		if name == "" {
			continue
		}
		items = append(items, cookieJSONItem{Name: name, Value: val})
	}
	if !recognized {
		return "", false
	}
	return joinOrderedCookiePairs(items), true
}

// cookieFromInput accepts 5 formats:
// 1) Raw "Cookie: k=v; …" or "k=v; …"
// 2) DevTools Copy as cURL (bash or Windows cmd)
// 3) DevTools Copy as fetch / Node.js fetch
// 4) Cookie-Editor / EditThisCookie JSON (array or {"cookies":[...]})
// 5) Netscape cookies.txt (keeping #HttpOnly_ rows and dropping expired rows)
func cookieFromInput(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)

	// 1. Copy as cURL (bash or Windows cmd)
	if strings.HasPrefix(low, "curl ") || strings.HasPrefix(low, "curl.exe ") {
		return extractCurlCookie(s)
	}

	// 1b. Copy as PowerShell (Windows Chrome/Edge DevTools)
	if strings.Contains(low, "invoke-webrequest") || strings.Contains(low, "invoke-restmethod") ||
		strings.Contains(low, "system.net.cookie") || strings.Contains(low, "webrequestsession") {
		return extractPowerShellCookie(s)
	}

	// 2. Copy as fetch / Node.js fetch
	if strings.HasPrefix(low, "fetch(") || strings.HasPrefix(low, "await fetch(") {
		return extractFetchCookie(s)
	}

	// 3. Cookie-Editor / EditThisCookie JSON
	if strings.HasPrefix(s, "[") {
		var items []cookieJSONItem
		if err := json.Unmarshal([]byte(s), &items); err == nil {
			return joinOrderedCookiePairs(items)
		}
	} else if strings.HasPrefix(s, "{") {
		var wrap struct {
			Cookies []cookieJSONItem `json:"cookies"`
			Cookie  string           `json:"cookie"`
		}
		if err := json.Unmarshal([]byte(s), &wrap); err == nil {
			if wrap.Cookies != nil {
				return joinOrderedCookiePairs(wrap.Cookies)
			}
			if c := strings.TrimSpace(wrap.Cookie); c != "" {
				return c
			}
		}
	}

	// 4. Netscape cookies.txt or DevTools Application->Cookies TSV
	if parsed, ok := parseNetscapeCookies(s, time.Now().Unix()); ok {
		return parsed
	}
	if parsed, ok := parseDevToolsCookiesTSV(s); ok {
		return parsed
	}

	// 5. Multi-line HTTP Request Headers block (e.g. DevTools Headers copy)
	if strings.Contains(s, "\n") {
		if h := extractMultilineHeaderCookie(s); h != "" {
			return h
		}
	}

	// 6. Raw Cookie header or k=v; ...
	if len(s) >= len("cookie:") && strings.EqualFold(s[:len("cookie:")], "cookie:") {
		s = strings.TrimSpace(s[len("cookie:"):])
	}
	if (strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`)) ||
		(strings.HasPrefix(s, `'`) && strings.HasSuffix(s, `'`)) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func (a *app) dyPasteForm(c *ui.Context, st *dyPasteSessionState, inLogin bool) {
	closeForm := func() {
		if inLogin {
			a.loginOpen = false
		} else {
			st.wipe()
		}
	}
	ui.Column(c.Key("dy-paste-form")).FillWidth().Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tl("Cookie 登录抖音")).FontSize(16).FontWeight(boldWeight(700)).TextColor(pal.strong).Grow(1)
			if iconButton(c.Key("dy-paste-close"), iconClose, 15, pal.muted, "关闭").Clicked() {
				closeForm()
			}
		})
		ui.Text(c, tl("在浏览器登录 douyin.com 后，粘贴请求头中的 Cookie（key=val; ...）或 Cookie-Editor 导出的 JSON 数组。")).
			FontSize(12).LineHeight(1.45).TextColor(pal.muted)
		focused := c.Focused(st.box)
		ui.Row(c.Key("dy-paste-box")).FillWidth().MinHeight(96).Padding(9, 11).Radius(fluentRadiusCard).
			Background(onOff(focused, pal.searchFocus, pal.searchTint)).
			Border(1, onOff(focused, pal.focusBorder, pal.searchBorder)).Children(func() {
			ui.TextAreaBase(c.Key("dy-paste-input"), &st.draft).Bind(&st.box).
				Grow(1).MinWidth(0).MaxHeight(150).FontSize(12).
				Placeholder(tl("粘贴 Cookie 请求头（sessionid=...）或 JSON Cookie 数组")).Label(tl("抖音 Cookie 输入框"))
		})
		ui.Text(c, tl("验证登录前不会覆盖当前账号，登录成功后自动清除输入内容")).FontSize(11.5).TextColor(pal.faint)
		if st.errText != "" {
			ui.Box(c).FillWidth().Padding(8, 10).Radius(8).Background(pal.hover).Border(1, pal.hairline).Children(func() {
				ui.Text(c, tl(st.errText)).FontSize(12).TextColor(pal.accent).MaxLines(3)
			})
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			paste := ui.Button(c.Key("dy-paste-clip"), tl("从剪贴板粘贴")).Disabled(st.busy)
			a.pasteButton(paste, dyPasteReadClipboardFn, func(raw string) {
				if clip := strings.TrimSpace(raw); clip == "" {
					st.errText = "剪贴板里没有内容"
				} else {
					st.draft, st.errText = clip, ""
				}
			})
			if inLogin && ui.Button(c.Key("dy-paste-back-qr"), tl("返回扫码")).Disabled(st.busy).Clicked() {
				a.leaveDyPasteInLogin()
			}
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("dy-paste-cancel"), tl("取消")).Disabled(st.busy).Clicked() {
				closeForm()
			}
			if ui.Button(c.Key("dy-paste-submit"), tl(onOff(st.busy, "验证中…", "验证并登录"))).Disabled(st.busy).Clicked() {
				a.submitDyPasteSession(st.draft)
			}
		})
	})
}

func (a *app) dyPasteDialog(c *ui.Context) {
	st := a.dyPasteState()
	if !st.open {
		return
	}
	w, _ := c.Size()
	wasOpen := st.open
	ui.DialogBase(c.Key("dy-paste-dialog"), &st.open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.55))
		panel.Width(min(480, max(340, w-48))).Padding(20, 22, 20, 22).Radius(fluentRadiusCard).
			Background(pal.popover).Border(1, pal.popoverBd).
			Shadow(0, 10, 30, -6, pal.cardShadow).Label(tl("Cookie 登录抖音"))
		a.dyPasteForm(c, st, false)
	})
	if wasOpen && !st.open {
		st.wipe()
	}
}
