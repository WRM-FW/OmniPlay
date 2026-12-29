package app

import (
	"errors"
	"fmt"
	"io"
	"log"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

// cliKind discriminates what a parsed command line asks OmniPlay to do.
type cliKind uint8

const (
	cliKindNone cliKind = iota
	cliKindHelp
	cliKindVersion
	cliKindMode
	cliKindSecondary
	cliKindHubSearch
	cliKindControl
)

// cliControl identifies a background playback control command.
type cliControl uint8

const (
	cliControlToggle cliControl = iota + 1
	cliControlPause
	cliControlNext
	cliControlPrev
	cliControlMute
)

// CLICommand is the validated domain command parsed from os.Args[1:].
type CLICommand struct {
	Kind    cliKind
	Mode    appMode
	Query   string
	Control cliControl
}

// cliState holds per-app runtime state for CLI dispatch.
type cliState struct {
	bringToFront func() // test hook; nil uses the real window/tray restore
}

// cliInbox buffers OnSecondInstance deliveries that arrive before WhenReady
// creates the window, then forwards later ones onto the UI thread.
type cliInbox struct {
	mu      sync.Mutex
	app     *app
	pending [][]string
}

func (q *cliInbox) push(args []string) {
	cp := append([]string(nil), args...)
	q.mu.Lock()
	a := q.app
	if a == nil {
		q.pending = append(q.pending, cp)
		q.mu.Unlock()
		return
	}
	q.mu.Unlock()
	a.post(func() {
		a.handleSecondInstance(cp)
	})
}

func (q *cliInbox) attach(a *app) {
	q.mu.Lock()
	q.app = a
	queued := q.pending
	q.pending = nil
	q.mu.Unlock()
	for _, args := range queued {
		a.handleSecondInstance(args)
	}
}

// VersionString returns the terminal-friendly OmniPlay version line.
func VersionString() string {
	v := strings.TrimSpace(mygo.App.Version())
	if v == "" {
		return fmt.Sprintf("OmniPlay dev (%s/%s)", runtime.GOOS, runtime.GOARCH)
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		v = "v" + v
	}
	return fmt.Sprintf("OmniPlay %s (%s/%s)", v, runtime.GOOS, runtime.GOARCH)
}

// CLIUsage returns the concise CLI help text printed by -h/--help/help.
func CLIUsage() string {
	return strings.TrimSpace(`OmniPlay 命令行用法

用法:
  omniplay [命令] [选项] [关键词...]

模式与搜索（冷启动或唤起运行中的实例）:
  omniplay home [关键词...]          切到聚合主页；带关键词时打开跨平台聚合搜索（别名 aggregate、/home）
  omniplay bili [关键词|BV号|链接]    切到哔哩哔哩搜索或直开视频/链接（别名 bilibili、/bili）
  omniplay yt [关键词|链接|视频ID]    切到 YouTube 搜索或直开视频（别名 youtube、/yt）
  omniplay dy [关键词...]            切到抖音并搜索（别名 douyin、/dy）
  omniplay tt [关键词...]            切到 TikTok 并搜索（别名 tiktok、/tt）
  omniplay --mode <模式> [词]        按模式名打开并搜索（home、bilibili、youtube、douyin、tiktok）
  omniplay --new-window [模式] [词]  在独立副屏窗口打开指定模式（别名 --secondary，支持双屏同看）
  omniplay search <关键词...>        打开跨平台聚合搜索（别名 hub）

后台播放控制（不抢窗口焦点）:
  omniplay toggle                    播放 / 暂停切换
  omniplay pause                     暂停当前播放
  omniplay next                      下一条视频 / 下一集
  omniplay prev                      上一条视频 / 上一集
  omniplay mute                      静音 / 取消静音

其他:
  omniplay -h, --help, help          显示此帮助信息
  omniplay -v, --version, version    显示版本号

常用示例:
  omniplay bili BV1xx411c7mD
  omniplay yt lofi
  omniplay --new-window bili
  omniplay search 凡人修仙传
  omniplay pause`) + "\n"
}

// RunCLI handles terminal-only subcommands (--help, --version) and rejects
// invalid CLI invocations before the GUI or single-instance lock starts.
// When handled is false, main should continue to app.Run().
// main calls InitRuntimePaths first, so a dev build's CLI works in
// OmniPlay-dev as its window does. RunCLI itself changes no process-wide paths.
func RunCLI(args []string, stdout, stderr io.Writer) (exitCode int, handled bool) {
	cmd, err := ParseCLI(args)
	if err != nil {
		fmt.Fprintf(stderr, "omniplay: %v\n", err)
		fmt.Fprintln(stderr, "运行 \"omniplay --help\" 查看可用命令")
		return 2, true
	}
	switch cmd.Kind {
	case cliKindHelp:
		fmt.Fprint(stdout, CLIUsage())
		return 0, true
	case cliKindVersion:
		fmt.Fprintln(stdout, VersionString())
		return 0, true
	default:
		return 0, false
	}
}

// ParseCLI parses args into a CLICommand, dropping OS launcher noise
// (Go -test.*) and internal update-relaunch flags (--resume=...). Only
// OmniPlay's five modes are accepted; a removed mode's or a plugin's name
// is an error, not a silent fall-back.
func ParseCLI(args []string) (CLICommand, error) {
	clean := filterSystemArgs(args)
	if len(clean) == 0 {
		return CLICommand{Kind: cliKindNone}, nil
	}
	sub := clean[0]
	rest := clean[1:]
	lower := strings.ToLower(sub)

	switch lower {
	case "-h", "--help", "help":
		return CLICommand{Kind: cliKindHelp}, nil
	case "-v", "--version", "version":
		return CLICommand{Kind: cliKindVersion}, nil
	case "--new-window", "--secondary":
		return parseCLISecondaryArgs(rest)
	case "-m", "--mode":
		if len(rest) == 0 || strings.TrimSpace(rest[0]) == "" {
			return CLICommand{}, errors.New("--mode 需要指定模式名称")
		}
		if rest[0] == "-h" || rest[0] == "--help" {
			return CLICommand{Kind: cliKindHelp}, nil
		}
		mode, ok := parseCLIMode(rest[0])
		if !ok {
			return CLICommand{}, unknownCLIModeError(rest[0])
		}
		return parseCLIModeArgs(mode, rest[1:])
	}
	for _, prefix := range []string{"--mode=", "-m="} {
		if rawMode, ok := strings.CutPrefix(sub, prefix); ok {
			rawMode = strings.TrimSpace(rawMode)
			if rawMode == "" {
				return CLICommand{}, fmt.Errorf("%s 需要指定模式名称", strings.TrimSuffix(prefix, "="))
			}
			mode, ok := parseCLIMode(rawMode)
			if !ok {
				return CLICommand{}, unknownCLIModeError(rawMode)
			}
			return parseCLIModeArgs(mode, rest)
		}
	}
	for _, prefix := range []string{"--new-window=", "--secondary="} {
		if rawMode, ok := strings.CutPrefix(lower, prefix); ok {
			rawOriginal := strings.TrimSpace(sub[len(prefix):])
			if strings.TrimSpace(rawMode) == "" {
				return CLICommand{}, fmt.Errorf("%s 需要指定模式名称", strings.TrimSuffix(prefix, "="))
			}
			return parseCLISecondaryArgs(append([]string{rawOriginal}, rest...))
		}
	}

	if ctrl, ok := parseCLIControl(lower); ok {
		return parseCLIControlArgs(ctrl, rest)
	}
	if lower == "search" || lower == "/search" || lower == "hub" || lower == "/hub" {
		return parseCLIHubSearchArgs(rest)
	}
	if mode, ok := parseCLIMode(lower); ok {
		return parseCLIModeArgs(mode, rest)
	}

	if strings.HasPrefix(sub, "-") {
		return CLICommand{}, fmt.Errorf("未知选项: %s", sub)
	}
	return CLICommand{}, fmt.Errorf("未知命令: %s", sub)
}

func unknownCLIModeError(raw string) error {
	return fmt.Errorf("未知模式: %s（支持 home、bilibili、youtube、douyin、tiktok）", raw)
}

func filterSystemArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-test.") || strings.HasPrefix(arg, resumeFlag) {
			continue
		}
		out = append(out, arg)
	}
	return out
}

// parseCLIMode is the mode token names: OmniPlay's five modes and their
// aliases. A removed mode's name does not parse.
func parseCLIMode(token string) (appMode, bool) {
	key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(token, "/")))
	switch key {
	case "home", "aggregate", "omniplay", "主页":
		return modeHome, true
	case "bili", "bilibili", "b站":
		return modeBili, true
	case "yt", "youtube":
		return modeYouTube, true
	case "dy", "douyin", "mydouyin", "抖音":
		return modeDouyin, true
	case "tt", "tiktok":
		return modeTikTok, true
	}
	return modeHome, false
}

func parseCLIControl(token string) (cliControl, bool) {
	switch strings.TrimPrefix(token, "/") {
	case "toggle", "playpause", "play-pause":
		return cliControlToggle, true
	case "pause":
		return cliControlPause, true
	case "next":
		return cliControlNext, true
	case "prev", "previous":
		return cliControlPrev, true
	case "mute":
		return cliControlMute, true
	default:
		return 0, false
	}
}

func parseCLIControlArgs(ctrl cliControl, rest []string) (CLICommand, error) {
	for _, tok := range rest {
		if tok == "-h" || tok == "--help" {
			return CLICommand{Kind: cliKindHelp}, nil
		}
		return CLICommand{}, fmt.Errorf("播放控制命令不接受额外参数: %s", tok)
	}
	return CLICommand{Kind: cliKindControl, Control: ctrl}, nil
}

func parseCLIHubSearchArgs(rest []string) (CLICommand, error) {
	var words []string
	afterDash := false
	for _, tok := range rest {
		if !afterDash {
			if tok == "--" {
				afterDash = true
				continue
			}
			if tok == "-h" || tok == "--help" {
				return CLICommand{Kind: cliKindHelp}, nil
			}
			if strings.HasPrefix(tok, "-") {
				return CLICommand{}, fmt.Errorf("未知选项: %s（若关键词以 - 开头，请放在 -- 之后）", tok)
			}
		}
		words = append(words, tok)
	}
	q := strings.TrimSpace(strings.Join(words, " "))
	if q == "" {
		return CLICommand{}, errors.New("search 需要提供搜索关键词")
	}
	return CLICommand{Kind: cliKindHubSearch, Query: q}, nil
}

func parseCLIModeArgs(mode appMode, rest []string) (CLICommand, error) {
	cmd := CLICommand{Kind: cliKindMode, Mode: mode}
	var words []string
	afterDash := false
	for _, tok := range rest {
		if !afterDash {
			if tok == "--" {
				afterDash = true
				continue
			}
			if tok == "-h" || tok == "--help" {
				return CLICommand{Kind: cliKindHelp}, nil
			}
			if tok == "--new-window" || tok == "--secondary" {
				cmd.Kind = cliKindSecondary
				continue
			}
			if strings.HasPrefix(tok, "-") {
				return CLICommand{}, fmt.Errorf("未知选项: %s（若关键词以 - 开头，请放在 -- 之后）", tok)
			}
		}
		words = append(words, tok)
	}
	cmd.Query = strings.TrimSpace(strings.Join(words, " "))
	return cmd, nil
}

func parseCLISecondaryArgs(rest []string) (CLICommand, error) {
	if len(rest) == 0 {
		return CLICommand{Kind: cliKindSecondary, Mode: modeNone}, nil
	}
	first := strings.TrimSpace(rest[0])
	lower := strings.ToLower(first)
	switch lower {
	case "-h", "--help", "help":
		return CLICommand{Kind: cliKindHelp}, nil
	case "-m", "--mode":
		if len(rest) < 2 || strings.TrimSpace(rest[1]) == "" {
			return CLICommand{}, errors.New("--mode 需要指定模式名称")
		}
		if rest[1] == "-h" || rest[1] == "--help" {
			return CLICommand{Kind: cliKindHelp}, nil
		}
		mode, ok := parseCLIMode(rest[1])
		if !ok {
			return CLICommand{}, unknownCLIModeError(rest[1])
		}
		cmd, err := parseCLIModeArgs(mode, rest[2:])
		if err != nil {
			return CLICommand{}, err
		}
		if cmd.Kind == cliKindMode {
			cmd.Kind = cliKindSecondary
		}
		return cmd, nil
	}
	if strings.HasPrefix(first, "-") {
		return CLICommand{}, fmt.Errorf("未知选项: %s", first)
	}
	mode, ok := parseCLIMode(lower)
	if !ok {
		return CLICommand{}, unknownCLIModeError(first)
	}
	cmd, err := parseCLIModeArgs(mode, rest[1:])
	if err != nil {
		return CLICommand{}, err
	}
	if cmd.Kind == cliKindMode {
		cmd.Kind = cliKindSecondary
	}
	return cmd, nil
}

func stripSecondInstanceProgramArg(args []string) []string {
	if len(args) == 0 {
		return args
	}
	first := strings.TrimSpace(args[0])
	if !strings.ContainsAny(first, `/\`) && !strings.HasSuffix(strings.ToLower(first), ".exe") {
		return args
	}
	name := first
	if idx := strings.LastIndexAny(first, `/\`); idx >= 0 {
		name = first[idx+1:]
	}
	base := strings.ToLower(strings.TrimSuffix(strings.ToLower(name), ".exe"))
	// mydouyin/douyin: a forwarded invocation of the ten-mode original.
	if base == "omniplay" || base == "mydouyin" || base == "douyin" {
		return args[1:]
	}
	return args
}

// applyLaunchCLI runs any CLI command passed to a cold-started instance after
// WhenReady initializes the window and default mode.
func (a *app) applyLaunchCLI(args []string) {
	cmd, err := ParseCLI(args)
	if err != nil {
		log.Printf("cli: ignore launch args %q: %v", args, err)
		return
	}
	if cmd.Kind == cliKindNone {
		return
	}
	a.executeCLI(cmd, false)
}

// handleSecondInstance runs arguments forwarded from a second process over
// mygo's single-instance socket.
func (a *app) handleSecondInstance(args []string) {
	args = stripSecondInstanceProgramArg(args)
	cmd, err := ParseCLI(args)
	if err != nil {
		log.Printf("cli: ignore second-instance args %q: %v", args, err)
		return
	}
	if cmd.Kind == cliKindNone {
		a.resumeLaunch(args)
		a.cliBringToFront()
		return
	}
	a.executeCLI(cmd, true)
}

func (a *app) executeCLI(cmd CLICommand, fromSecondInstance bool) {
	switch cmd.Kind {
	case cliKindMode:
		if fromSecondInstance {
			a.cliBringToFront()
		}
		a.cliRunMode(cmd)
		a.redraw()
	case cliKindSecondary:
		if fromSecondInstance && (a.inTray || a.bossHidden) {
			a.cliBringToFront()
		}
		a.cliRunSecondary(cmd)
		a.redraw()
	case cliKindHubSearch:
		if fromSecondInstance {
			a.cliBringToFront()
		}
		a.openHubSearch(cmd.Query)
		a.redraw()
	case cliKindControl:
		// Control commands intentionally avoid bringing the window to front so
		// terminal coding stays uninterrupted.
		a.cliRunControl(cmd.Control)
		a.redraw()
	}
}

func (a *app) cliBringToFront() {
	if a.cli.bringToFront != nil {
		a.cli.bringToFront()
		return
	}
	if a.win == nil {
		return
	}
	if a.inTray || a.bossHidden {
		a.showFromTray()
		mygo.App.Focus()
		a.win.Invalidate()
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	mygo.App.Focus()
	a.win.Focus()
	a.win.Invalidate()
}

func (a *app) cliRunSecondary(cmd CLICommand) {
	a.hubUI.open = false
	a.openSplitWindow(cmd.Mode)
	if cmd.Query == "" || !a.split.on || a.split.side == modeNone {
		return
	}
	a.split.picker.open = true
	a.split.picker.mode = a.split.side
	a.split.picker.query = cmd.Query
	a.splitPickerSearch()
}

func (a *app) cliRunMode(cmd CLICommand) {
	a.hubUI.open = false
	if cmd.Query != "" {
		a.switchMainMode(cmd.Mode)
	} else if a.mode != cmd.Mode {
		a.switchMode(cmd.Mode)
	}
	if cmd.Query == "" {
		return
	}
	switch cmd.Mode {
	case modeHome:
		a.openHubSearch(cmd.Query) // the aggregate search across the four platforms
	case modeDouyin:
		a.search(cmd.Query)
	case modeTikTok:
		if a.mode == modeTikTok {
			a.search(cmd.Query)
		}
	case modeBili:
		a.biliSearch(cmd.Query)
	case modeYouTube:
		a.ytSearch(cmd.Query)
	}
}

func (a *app) cliRunControl(ctrl cliControl) {
	switch ctrl {
	case cliControlToggle:
		if toggle := a.playPause(false, false); toggle != nil {
			toggle()
		}
	case cliControlPause:
		a.cliPause()
	case cliControlNext:
		a.cliStep(1)
	case cliControlPrev:
		a.cliStep(-1)
	case cliControlMute:
		a.cliMute()
	}
}

func (a *app) cliPause() {
	a.pausePlayback()
}

func (a *app) cliStep(delta int) {
	switch {
	case a.isShortVideo():
		if p := a.cur(); p != nil && p.plays() {
			a.stepVideo(p, delta, a.clockNow())
		}
	case a.biliPlaying():
		a.biliStepPart(delta)
	}
}

func (a *app) cliMute() {
	a.setVolume(a.volume, !a.muted)
}
