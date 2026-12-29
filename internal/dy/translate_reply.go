package dy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode"
)

// Generic subtitle/translation helpers shared by the Douyin surface and
// internal/aisub; they used to live in the removed TikTok package.

type translateReplyError struct {
	provider string
	status   int
	detail   string
}

func (e *translateReplyError) Error() string {
	if e.detail != "" {
		return fmt.Sprintf("翻译服务返回 HTTP %d (%s)", e.status, e.detail)
	}
	return fmt.Sprintf("翻译服务返回 HTTP %d", e.status)
}

// IsMostlyChinese reports whether s already contains predominantly Chinese characters.
func IsMostlyChinese(s string) bool {
	var han, letters int
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			han++
			letters++
		} else if unicode.IsLetter(r) {
			letters++
		}
	}
	if letters == 0 {
		return true
	}
	return han >= 2 && han*100 >= letters*35
}

// ParseGoogleTranslateReply decodes the nested JSON array returned by
// translate.googleapis.com/translate_a/single?client=gtx&dt=t.
func ParseGoogleTranslateReply(body []byte) (string, error) {
	var top []any
	if err := json.Unmarshal(body, &top); err != nil {
		return "", err
	}
	if len(top) == 0 {
		return "", fmt.Errorf("translate: empty translate response")
	}
	sentences, ok := top[0].([]any)
	if !ok {
		return "", fmt.Errorf("translate: unexpected translate payload")
	}
	var b strings.Builder
	for _, item := range sentences {
		seg, ok := item.([]any)
		if !ok || len(seg) == 0 {
			continue
		}
		if part, ok := seg[0].(string); ok {
			b.WriteString(part)
		}
	}
	return strings.TrimSpace(b.String()), nil
}

// ParseClients5TranslateReply decodes the JSON array returned by
// clients5.google.com/translate_a/t?client=dict-chrome-ex.
// It supports both `[["translated","srcLang"], ...]` and `["translated1", ...]`.
func ParseClients5TranslateReply(body []byte, expected int) ([]string, error) {
	var raw []any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("translate: empty clients5 translate response")
	}
	// Single-item flat shape: ["translated", "en"]
	if expected == 1 {
		if first, ok := raw[0].(string); ok {
			return []string{strings.TrimSpace(first)}, nil
		}
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		switch v := item.(type) {
		case []any:
			if len(v) > 0 {
				if s, ok := v[0].(string); ok {
					out = append(out, strings.TrimSpace(s))
				}
			}
		case string:
			out = append(out, strings.TrimSpace(v))
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("translate: unexpected clients5 translate payload")
	}
	return out, nil
}

// ParseMyMemoryTranslateReply decodes api.mymemory.translated.net/get JSON.
func ParseMyMemoryTranslateReply(body []byte) (string, error) {
	var payload struct {
		ResponseData struct {
			TranslatedText string `json:"translatedText"`
		} `json:"responseData"`
		QuotaFinished   bool   `json:"quotaFinished"`
		ResponseStatus  any    `json:"responseStatus"`
		ResponseDetails string `json:"responseDetails"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", err
	}
	if payload.QuotaFinished {
		return "", &translateReplyError{provider: "mymemory", status: http.StatusTooManyRequests, detail: "quota"}
	}
	switch st := payload.ResponseStatus.(type) {
	case float64:
		if int(st) != http.StatusOK && int(st) != 0 {
			return "", &translateReplyError{provider: "mymemory", status: int(st), detail: payload.ResponseDetails}
		}
	case string:
		if st != "" && st != "200" {
			return "", &translateReplyError{provider: "mymemory", status: http.StatusTooManyRequests, detail: payload.ResponseDetails}
		}
	}
	text := strings.TrimSpace(payload.ResponseData.TranslatedText)
	if strings.Contains(strings.ToUpper(text), "MYMEMORY WARNING") {
		return "", &translateReplyError{provider: "mymemory", status: http.StatusTooManyRequests, detail: "quota"}
	}
	if text == "" {
		return "", fmt.Errorf("translate: empty mymemory translate response")
	}
	return text, nil
}
