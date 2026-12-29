package aisub

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"douyin/internal/dy"
)

// The built-in free translation chain (TranslateFree): clients5, then
// translate.googleapis.com, then MyMemory, with a per-provider cooldown
// after a 429 and a line cache. It serves every platform's subtitles; it
// used to live in the removed YouTube package, whose client aisub borrowed
// for this alone.

const (
	clients5Provider = iota
	googleProvider
	myMemoryProvider
)

const freeTranslateUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var errTranslationCooling = errors.New("aisub: translation provider in cooldown")

type freeTranslator struct {
	http     *http.Client
	mu       sync.RWMutex
	cache    map[string]string
	cooldown [3]time.Time
}

// isChinese is whether s is Chinese already, so that translating it into
// Chinese leaves it as it is: mostly Han, with no kana or hangul, which make
// a line of kanji Japanese or Korean.
func isChinese(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return false
		}
	}
	return dy.IsMostlyChinese(s)
}

// translateLines translates unique lines in bounded batches and restores
// them to line order. sourceLang is for providers that require it; a line
// already in the target language comes back as itself.
func (f *freeTranslator) translateLines(ctx context.Context, lines []string, sourceLang, targetLang string) ([]string, error) {
	if len(lines) == 0 {
		return lines, nil
	}
	if targetLang == "" {
		targetLang = "zh-CN"
	}
	out := make([]string, len(lines))
	if sourceLang == "" {
		sourceLang = "en"
	}
	cachePrefix := sourceLang + "\x00" + targetLang + "\x00"
	var texts []string
	index := make(map[string]int)
	lineIndex := make([]int, len(out))
	f.mu.RLock()
	for i := range out {
		text := strings.TrimSpace(lines[i])
		lineIndex[i] = -1
		if text == "" || ((targetLang == "zh" || strings.HasPrefix(strings.ToLower(targetLang), "zh-")) && isChinese(text)) {
			out[i] = text
			continue
		}
		if cached, ok := f.cache[cachePrefix+text]; ok {
			out[i] = cached
			continue
		}
		idx, ok := index[text]
		if !ok {
			idx = len(texts)
			index[text] = idx
			texts = append(texts, text)
		}
		lineIndex[i] = idx
	}
	f.mu.RUnlock()
	if len(texts) == 0 {
		return out, nil
	}

	const batchSize, maxWorkers = 24, 6
	batches := (len(texts) + batchSize - 1) / batchSize
	translated := make([]string, len(texts))
	errs := make([]error, batches)
	workers := min(batches, maxWorkers)
	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			for batch := worker; batch < batches && ctx.Err() == nil; batch += workers {
				start, end := batch*batchSize, min((batch+1)*batchSize, len(texts))
				result, err := f.translateBatch(ctx, texts[start:end], sourceLang, targetLang)
				copy(translated[start:end], result)
				errs[batch] = err
			}
		})
	}
	group.Wait()

	var anyTranslated bool
	f.mu.Lock()
	for i, text := range translated {
		if text != "" {
			anyTranslated = true
			if len(f.cache) >= 4000 {
				clear(f.cache)
			}
			f.cache[cachePrefix+texts[i]] = text
		}
	}
	f.mu.Unlock()
	for i, idx := range lineIndex {
		if idx >= 0 && translated[idx] != "" {
			out[i] = translated[idx]
		}
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if !anyTranslated {
		for _, err := range errs {
			if err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

func (f *freeTranslator) translateRequest(ctx context.Context, provider int, method, endpoint string, form url.Values) ([]byte, error) {
	f.mu.RLock()
	until := f.cooldown[provider]
	f.mu.RUnlock()
	if time.Now().Before(until) {
		return nil, errTranslationCooling
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	}
	req.Header.Set("User-Agent", freeTranslateUA)
	resp, err := f.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		now := time.Now()
		until := now.Add(time.Minute)
		if value := resp.Header.Get("Retry-After"); value != "" {
			if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
				until = now.Add(time.Duration(min(seconds, 3600)) * time.Second)
			} else if date, err := http.ParseTime(value); err == nil && date.After(now) {
				until = date
			}
		}
		f.mu.Lock()
		if until.After(f.cooldown[provider]) {
			f.cooldown[provider] = until
		}
		f.mu.Unlock()
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aisub: translate HTTP %d", resp.StatusCode)
	}
	return body, err
}

func (f *freeTranslator) translateBatch(ctx context.Context, texts []string, sourceLang, targetLang string) ([]string, error) {
	lang := url.QueryEscape(targetLang)
	endpoint := "https://clients5.google.com/translate_a/t?client=dict-chrome-ex&sl=auto&tl=" + lang
	body, err := f.translateRequest(ctx, clients5Provider, http.MethodPost, endpoint, url.Values{"q": texts})
	if err == nil {
		if out, err := dy.ParseClients5TranslateReply(body, len(texts)); err == nil && len(out) == len(texts) {
			return out, nil
		}
	}

	// A joined reply is usable only if its line boundaries match the lines.
	joined := strings.Join(texts, "\n")
	if len(texts) == 1 || strings.Count(joined, "\n") == len(texts)-1 {
		endpoint = "https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=" + lang + "&dt=t"
		body, err = f.translateRequest(ctx, googleProvider, http.MethodPost, endpoint, url.Values{"q": {joined}})
		if err == nil {
			if reply, err := dy.ParseGoogleTranslateReply(body); err == nil && reply != "" {
				if lines := translatedLines(reply, len(texts)); lines != nil {
					return lines, nil
				}
			}
		}
	}
	return f.translateMyMemory(ctx, texts, sourceLang, targetLang)
}

func translatedLines(reply string, count int) []string {
	if count == 1 {
		return []string{strings.TrimSpace(reply)}
	}
	lines := strings.Split(strings.ReplaceAll(reply, "\r\n", "\n"), "\n")
	if len(lines) != count {
		return nil
	}
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines
}

func (f *freeTranslator) translateMyMemory(ctx context.Context, texts []string, sourceLang, targetLang string) ([]string, error) {
	const maxChunk = 380
	out := make([]string, len(texts))
	var firstErr error
	for start := 0; start < len(texts); {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		end, size := start+1, len(texts[start])
		if !strings.ContainsAny(texts[start], "\r\n") {
			for end < len(texts) && size+1+len(texts[end]) <= maxChunk && !strings.ContainsAny(texts[end], "\r\n") {
				size += 1 + len(texts[end])
				end++
			}
		}
		text := strings.Join(texts[start:end], "\n")
		if len(text) > 500 {
			if firstErr == nil {
				firstErr = errors.New("aisub: subtitle exceeds the MyMemory query limit")
			}
			start = end
			continue
		}
		query := url.Values{"q": {text}, "langpair": {sourceLang + "|" + targetLang}}
		body, err := f.translateRequest(ctx, myMemoryProvider, http.MethodGet, "https://api.mymemory.translated.net/get?"+query.Encode(), nil)
		if err == nil {
			var reply string
			reply, err = dy.ParseMyMemoryTranslateReply(body)
			if err == nil {
				lines := translatedLines(reply, end-start)
				if lines == nil {
					err = errors.New("aisub: MyMemory changed subtitle line boundaries")
				} else {
					copy(out[start:end], lines)
				}
			}
		}
		if errors.Is(err, errTranslationCooling) {
			if firstErr != nil {
				return out, firstErr
			}
			return out, err
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
		start = end
	}
	return out, firstErr
}

// TranslateFreeLines translates lines into targetLang with the built-in
// free chain, for subtitle, description and comment translation outside an
// AI-subtitle session.
func TranslateFreeLines(ctx context.Context, lines []string, targetLang string) ([]string, error) {
	return freeTranslation.translateLines(ctx, lines, "", targetLang)
}
