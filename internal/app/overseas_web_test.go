package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

func TestOverseasSessionFallback(t *testing.T) {
	original := newOverseasSession
	defer func() { newOverseasSession = original }()
	attempts := 0
	newOverseasSession = func(mygo.SessionOptions) (*mygo.Session, error) {
		attempts++
		return nil, errors.New("mygo: proxied session conflicts with WEBVIEW2_USER_DATA_FOLDER")
	}
	a := &app{}
	for i, proxy := range []string{"http://127.0.0.1:7890", "http://127.0.0.1:7891"} {
		if err := a.applyProxySetting(proxy); err != nil {
			t.Fatal(err)
		}
		if opts, err := a.overseas.pageOptions(); err != nil || opts.Session != nil {
			t.Fatalf("expected default page session, err=%v", err)
		}
		if s, err := a.overseasCookieSession(); err != nil || s != mygo.DefaultSession() {
			t.Fatalf("expected default cookie session, err=%v", err)
		}
		if attempts != i+1 {
			t.Fatalf("session attempts = %d, want %d", attempts, i+1)
		}
	}
}

// The proxy setting picks the overseas session and the bridge's upstream;
// clearing it returns pages to the default session.
func TestOverseasSessionSwitch(t *testing.T) {
	type key struct {
		store mygo.CookiesModule
		site  string
	}
	jar := map[key]mygo.Cookie{}
	read, set, del := overseasCookies, setOverseasCookie, deleteOverseasCookie
	defer func() { overseasCookies, setOverseasCookie, deleteOverseasCookie = read, set, del }()
	overseasCookies = func(s *mygo.Session, site string) ([]mygo.Cookie, error) {
		if c, ok := jar[key{s.Cookies, site}]; ok {
			return []mygo.Cookie{c}, nil
		}
		return nil, nil
	}
	setOverseasCookie = func(m mygo.CookiesModule, c mygo.Cookie) error {
		jar[key{m, strings.TrimPrefix(c.Domain, ".")}] = c
		return nil
	}
	deleteOverseasCookie = func(m mygo.CookiesModule, c mygo.Cookie) error {
		delete(jar, key{m, strings.TrimPrefix(c.Domain, ".")})
		return nil
	}

	a := &app{}
	proxySession := mygo.NewEphemeralSession()
	a.overseas.session = proxySession
	bridge, err := newWebProxy(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	a.overseas.bridge = bridge

	apply := func(raw string, want *mygo.Session) {
		t.Helper()
		if err := a.applyProxySetting(raw); err != nil {
			t.Fatal(err)
		}
		opts, err := a.overseas.pageOptions()
		if err != nil || opts.Session != want {
			t.Fatalf("wrong page session for %q: %v", raw, err)
		}
		up := bridge.upstream.Load()
		if raw == "" && up != nil || raw != "" && (up == nil || up.url.String() != raw) {
			t.Fatal("wrong bridge upstream")
		}
	}
	apply("", nil)
	apply("http://127.0.0.1:7890", proxySession)
	apply("socks5://127.0.0.1:7890", proxySession)
	if s, err := a.overseasCookieSession(); err != nil || s != proxySession {
		t.Fatalf("cookie session = %v, %v; want the proxy session", s, err)
	}
	apply("", nil)
	if s, err := a.overseasCookieSession(); err != nil || s != mygo.DefaultSession() {
		t.Fatalf("cookie session = %v, %v; want the default session", s, err)
	}

	// Clearing a site's cookies empties both sessions' jars for it.
	setOverseasCookie(proxySession.Cookies, mygo.Cookie{Name: "sessionid", Value: "x", Domain: ".example.com", Path: "/"})
	setOverseasCookie(mygo.DefaultSession().Cookies, mygo.Cookie{Name: "sessionid", Value: "y", Domain: ".example.com", Path: "/"})
	clearOverseasCookies(proxySession, "example.com")
	if len(jar) != 0 {
		t.Fatalf("cookies left after clear: %v", jar)
	}
}
