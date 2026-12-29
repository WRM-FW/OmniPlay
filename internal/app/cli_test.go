package app

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"douyin/internal/bili"
)

func waitCLI(t *testing.T, a *app, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(giveUp)
	for time.Now().Before(deadline) {
		for {
			select {
			case fn := <-a.posted:
				fn()
			default:
				goto check
			}
		}
	check:
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for CLI condition")
}

// OmniPlay's CLI names its five modes and their aliases; a removed mode's
// name is an error, not a silent fall-back.
func TestParseCLI(t *testing.T) {
	t.Parallel()
	t.Run("system noise and resume flag ignored", func(t *testing.T) {
		cases := [][]string{
			nil,
			{"-psn_0_123456"},
			{"-NSDocumentRevisionsDebugMode", "YES"},
			{"-AppleLanguages", "(zh-Hans)"},
			{"-test.v", "-test.run=TestFoo"},
			{"--resume=bili:BV1xx411c7mD"},
			{"-psn_0_999", "--resume=bili:BV1xx411c7mD"},
		}
		for _, args := range cases {
			cmd, err := ParseCLI(args)
			if err != nil {
				t.Fatalf("ParseCLI(%q) unexpected error: %v", args, err)
			}
			if cmd.Kind != cliKindNone {
				t.Fatalf("ParseCLI(%q) kind = %v, want cliKindNone", args, cmd.Kind)
			}
		}
	})

	t.Run("system noise stripped before real command", func(t *testing.T) {
		cmd, err := ParseCLI([]string{"-psn_0_123", "-NSDocumentRevisionsDebugMode", "YES", "bili", "凡人", "修仙传"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd.Kind != cliKindMode || cmd.Mode != modeBili || cmd.Query != "凡人 修仙传" {
			t.Fatalf("got %+v", cmd)
		}
	})

	t.Run("help and version", func(t *testing.T) {
		for _, arg := range []string{"-h", "--help", "help"} {
			cmd, err := ParseCLI([]string{arg})
			if err != nil || cmd.Kind != cliKindHelp {
				t.Fatalf("ParseCLI(%q) = (%+v, %v), want cliKindHelp", arg, cmd, err)
			}
		}
		cmd, err := ParseCLI([]string{"bili", "--help"})
		if err != nil || cmd.Kind != cliKindHelp {
			t.Fatalf("ParseCLI(bili --help) = (%+v, %v), want cliKindHelp", cmd, err)
		}
		for _, arg := range []string{"-v", "--version", "version"} {
			cmd, err := ParseCLI([]string{arg})
			if err != nil || cmd.Kind != cliKindVersion {
				t.Fatalf("ParseCLI(%q) = (%+v, %v), want cliKindVersion", arg, cmd, err)
			}
		}
	})

	t.Run("all modes hub search and controls", func(t *testing.T) {
		modeCases := []struct {
			arg  string
			want appMode
		}{
			{"home", modeHome},
			{"aggregate", modeHome},
			{"主页", modeHome},
			{"bili", modeBili},
			{"bilibili", modeBili},
			{"b站", modeBili},
			{"dy", modeDouyin},
			{"douyin", modeDouyin},
			{"抖音", modeDouyin},
			{"tt", modeTikTok},
			{"tiktok", modeTikTok},
		}
		for _, tc := range modeCases {
			cmd, err := ParseCLI([]string{tc.arg, "测试"})
			if err != nil || cmd.Kind != cliKindMode || cmd.Mode != tc.want || cmd.Query != "测试" {
				t.Fatalf("ParseCLI(%q) = (%+v, %v), want mode %v", tc.arg, cmd, err, tc.want)
			}
		}

		cmd, err := ParseCLI([]string{"search", "凡人", "修仙传"})
		if err != nil || cmd.Kind != cliKindHubSearch || cmd.Query != "凡人 修仙传" {
			t.Fatalf("search -> (%+v, %v)", cmd, err)
		}
		cmd, err = ParseCLI([]string{"hub", "三体"})
		if err != nil || cmd.Kind != cliKindHubSearch || cmd.Query != "三体" {
			t.Fatalf("hub -> (%+v, %v)", cmd, err)
		}
		cmd, err = ParseCLI([]string{"tt", "--", "-dQw4w9WgXc"})
		if err != nil || cmd.Mode != modeTikTok || cmd.Query != "-dQw4w9WgXc" {
			t.Fatalf("tt -- -> (%+v, %v)", cmd, err)
		}

		ctrlCases := []struct {
			arg  string
			want cliControl
		}{
			{"toggle", cliControlToggle},
			{"pause", cliControlPause},
			{"next", cliControlNext},
			{"prev", cliControlPrev},
			{"mute", cliControlMute},
		}
		for _, tc := range ctrlCases {
			cmd, err := ParseCLI([]string{tc.arg})
			if err != nil || cmd.Kind != cliKindControl || cmd.Control != tc.want {
				t.Fatalf("control %q -> (%+v, %v)", tc.arg, cmd, err)
			}
		}
	})

	t.Run("secondary window flags", func(t *testing.T) {
		for _, tc := range []struct {
			args     []string
			wantMode appMode
			wantQ    string
		}{
			{[]string{"--new-window"}, modeNone, ""},
			{[]string{"--secondary"}, modeNone, ""},
			{[]string{"--new-window", "tt"}, modeTikTok, ""},
			{[]string{"--secondary", "bili", "BV1xx411c7mD"}, modeBili, "BV1xx411c7mD"},
			{[]string{"--new-window=tt"}, modeTikTok, ""},
			{[]string{"--secondary=bili", "凡人修仙传"}, modeBili, "凡人修仙传"},
			{[]string{"--new-window", "--mode", "dy"}, modeDouyin, ""},
			{[]string{"tt", "--new-window"}, modeTikTok, ""},
			{[]string{"bili", "--secondary", "凡人修仙传"}, modeBili, "凡人修仙传"},
		} {
			cmd, err := ParseCLI(tc.args)
			if err != nil || cmd.Kind != cliKindSecondary || cmd.Mode != tc.wantMode || cmd.Query != tc.wantQ {
				t.Fatalf("ParseCLI(%q) = (%+v, %v), want secondary mode=%v q=%q", tc.args, cmd, err, tc.wantMode, tc.wantQ)
			}
		}
		for _, helpArgs := range [][]string{
			{"--new-window", "--help"},
			{"--secondary", "-h"},
		} {
			cmd, err := ParseCLI(helpArgs)
			if err != nil || cmd.Kind != cliKindHelp {
				t.Fatalf("ParseCLI(%q) = (%+v, %v), want cliKindHelp", helpArgs, cmd, err)
			}
		}
	})

	t.Run("invalid commands and flags fail clearly", func(t *testing.T) {
		bad := [][]string{
			{"unknown"},
			{"--bogus"},
			{"--new-window", "bogus-mode"},
			{"--new-window="},
			{"--secondary="},
			{"--new-window", "--unknown"},
			{"bili", "--unknown", "凡人"},
			{"yt", "lofi"},
			{"youtube"},
			{"hg", "龙王赘婿"},
			{"hongguo"},
			{"rr"},
			{"tv"},
			{"fq"},
			{"live"},
			{"xm"},
			{"search"},
			{"toggle", "extra"},
		}
		for _, args := range bad {
			if _, err := ParseCLI(args); err == nil {
				t.Fatalf("ParseCLI(%q) succeeded, want error", args)
			}
		}
	})
}

func TestRunCLI(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	code, handled := RunCLI([]string{"--help"}, &out, &errBuf)
	if !handled || code != 0 {
		t.Fatalf("--help = (%d, %v), want (0, true)", code, handled)
	}
	if !strings.Contains(out.String(), "omniplay bili") || !strings.Contains(out.String(), "omniplay home") {
		t.Fatalf("--help output missing expected usage: %s", out.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("--help wrote stderr: %s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code, handled = RunCLI([]string{"--version"}, &out, &errBuf)
	if !handled || code != 0 || !strings.HasPrefix(out.String(), "OmniPlay ") {
		t.Fatalf("--version = (%d, %v, %q)", code, handled, out.String())
	}

	out.Reset()
	errBuf.Reset()
	code, handled = RunCLI([]string{"bogus-cmd"}, &out, &errBuf)
	if !handled || code == 0 {
		t.Fatalf("invalid cmd = (%d, %v), want (non-zero, true)", code, handled)
	}
	if out.Len() != 0 || !strings.Contains(errBuf.String(), "--help") {
		t.Fatalf("invalid cmd stdout=%q stderr=%q", out.String(), errBuf.String())
	}

	// GUI commands and --resume= pass through to app.Run.
	for _, args := range [][]string{
		nil,
		{"--resume=bili:BV1xx411c7mD"},
		{"-psn_0_12345"},
		{"bili", "凡人修仙传"},
		{"--new-window"},
		{"--new-window", "tt"},
		{"--secondary", "bili"},
		{"pause"},
	} {
		out.Reset()
		errBuf.Reset()
		code, handled = RunCLI(args, &out, &errBuf)
		if handled || code != 0 {
			t.Fatalf("RunCLI(%q) = (%d, %v), want (0, false)", args, code, handled)
		}
	}
}

func TestCLIOtherModesAndHubSearch(t *testing.T) {
	t.Parallel()
	a := withRoots(&app{
		pages:  []*page{stub("推荐", 1)},
		posted: make(chan func(), 64),
		volume: 0.8,
		newBiliService: func(bili.Config) bili.Service {
			return &stubBiliService{}
		},
	})

	a.applyLaunchCLI([]string{"bili", "BV1xx411c7mD"})
	if a.mode != modeBili || a.bili == nil || a.bili.top() == nil || a.bili.top().kind != biliPagePlayer {
		t.Fatalf("bili BV launch did not open player: mode=%v top=%v", a.mode, a.bili)
	}

	a.applyLaunchCLI([]string{"tt", "猫猫"})
	if a.mode != modeTikTok || a.query != "猫猫" {
		t.Fatalf("tt launch did not search TikTok: mode=%v query=%q", a.mode, a.query)
	}

	a.applyLaunchCLI([]string{"search", "凡人修仙传"})
	if !a.hubUI.open || a.hubUI.mode != hubPanelSearch || a.hubUI.query != "凡人修仙传" {
		t.Fatalf("hub search state = (open=%v mode=%v query=%q)", a.hubUI.open, a.hubUI.mode, a.hubUI.query)
	}
}
