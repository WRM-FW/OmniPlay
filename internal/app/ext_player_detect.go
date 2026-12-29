package app

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var (
	errNoPlayableURL    = errors.New("omniplay: no playable stream url returned")
	errNoExternalPlayer = errors.New("omniplay: no external player available")
)

// externalPlayer describes one locally available desktop player for handoff.
// It lived in the removed TVBox package; external playback itself is shared
// by the four platforms, so the type moved here.
type externalPlayer struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Path string   `json:"path"`
	Args []string `json:"args,omitempty"`
	// Only set for a single mpv launch with an episode queue.
	mpvPlaylist *mpvPlaylist `json:"-"`
}

type mpvPlaylist struct {
	Before, After string
	Index         int
	StartSec      int
}

func extFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// customPlayerID is the ID of the player program the user picked by hand.
const customPlayerID = "custom"

// detectExternalPlayers lists the desktop players installed on this machine,
// led by custom, the program the user picked, when it still exists.
func detectExternalPlayers(custom string) []externalPlayer {
	var out []externalPlayer
	if custom = strings.TrimSpace(custom); custom != "" {
		if _, err := os.Stat(custom); err == nil {
			base := filepath.Base(custom)
			out = append(out, externalPlayer{ID: customPlayerID, Name: strings.TrimSuffix(base, filepath.Ext(base)) + "（自选）", Path: custom})
		}
	}
	add := func(id, name string, candidates ...string) {
		for _, c := range candidates {
			if c == "" {
				continue
			}
			if !strings.ContainsAny(c, `/\`) {
				if p, err := exec.LookPath(c); err == nil {
					out = append(out, externalPlayer{ID: id, Name: name, Path: p})
					return
				}
				continue
			}
			if _, err := os.Stat(c); err == nil {
				out = append(out, externalPlayer{ID: id, Name: name, Path: c})
				return
			}
		}
	}
	if runtime.GOOS == "windows" {
		pf, pf86 := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")
		local, home := os.Getenv("LOCALAPPDATA"), os.Getenv("USERPROFILE")
		join := func(base string, parts ...string) string {
			if base == "" {
				return ""
			}
			return filepath.Join(append([]string{base}, parts...)...)
		}
		inst := installedExes()
		add("potplayer", "PotPlayer", "PotPlayerMini64.exe", "PotPlayerMini.exe",
			join(pf, "DAUM", "PotPlayer", "PotPlayerMini64.exe"), join(pf, "PotPlayer", "PotPlayerMini64.exe"),
			join(pf86, "DAUM", "PotPlayer", "PotPlayerMini.exe"), inst["potplayermini64.exe"], inst["potplayermini.exe"])
		add("mpv", "mpv", "mpv.exe", join(pf, "mpv", "mpv.exe"), join(local, "Programs", "mpv", "mpv.exe"),
			join(home, "scoop", "apps", "mpv", "current", "mpv.exe"), join(os.Getenv("ProgramData"), "chocolatey", "bin", "mpv.exe"), inst["mpv.exe"])
		add("svp-mpv", "mpv（SVP）", join(pf86, "SVP 4", "mpv64", "mpv.exe"), join(pf, "SVP 4", "mpv64", "mpv.exe"))
		add("mpvnet", "mpv.net", "mpvnet.exe", join(pf, "mpv.net", "mpvnet.exe"), join(local, "Programs", "mpv.net", "mpvnet.exe"), inst["mpvnet.exe"])
		add("vlc", "VLC", "vlc.exe", join(pf, "VideoLAN", "VLC", "vlc.exe"), join(pf86, "VideoLAN", "VLC", "vlc.exe"), inst["vlc.exe"])
		add("mpc-hc", "MPC-HC", "mpc-hc64.exe", join(pf, "MPC-HC", "mpc-hc64.exe"),
			join(pf86, "K-Lite Codec Pack", "MPC-HC64", "mpc-hc64.exe"), inst["mpc-hc64.exe"])
	}
	return out
}

func validateExternalStreamURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errNoPlayableURL
	}
	if strings.ContainsAny(s, "\r\n\x00") {
		return "", fmt.Errorf("omniplay: invalid stream URL")
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("omniplay: unsupported external player URL scheme")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "rtmp", "rtmps":
	default:
		return "", fmt.Errorf("omniplay: unsupported external player URL scheme")
	}
	return s, nil
}

func cleanCLIValue(s string) string {
	return strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(strings.TrimSpace(s))
}

// buildExternalPlayerArgs returns the command that opens streamURL in player.
// macOS .app bundles go through `open -a`; mpv, VLC and PotPlayer binaries get
// title and header flags; any other binary gets just the URL.
func buildExternalPlayerArgs(player externalPlayer, streamURL, title string, headers map[string]string) (string, []string, error) {
	if strings.TrimSpace(player.Path) == "" {
		return "", nil, errNoExternalPlayer
	}
	streamURL, err := validateExternalStreamURL(streamURL)
	if err != nil {
		return "", nil, err
	}
	var opts []string
	for _, a := range player.Args {
		if a = cleanCLIValue(a); a != "" && a != "--" {
			opts = append(opts, a)
		}
	}
	title = cleanCLIValue(title)
	ua, referer := "", ""
	var other []string
	for k, v := range headers {
		if strings.TrimSpace(k) == "" || strings.ContainsAny(k, "\r\n\x00:") || strings.ContainsAny(v, "\r\n\x00") {
			continue
		}
		switch {
		case strings.EqualFold(k, "User-Agent"):
			ua = v
		case strings.EqualFold(k, "Referer"):
			referer = v
		default:
			other = append(other, k+": "+v)
		}
	}
	args := opts
	switch playerKind(player) {
	case "mpv":
		queue := player.mpvPlaylist
		if queue != nil {
			args = append(args, "--loop-file=no", fmt.Sprintf("--playlist-start=%d", queue.Index))
			if queue.Before != "" {
				args = append(args, "--playlist="+queue.Before)
			}
			// Scope the title and resume time to the current episode.
			args = append(args, "--{")
			if queue.StartSec >= 3 {
				args = append(args, fmt.Sprintf("--start=%d", queue.StartSec))
			}
		}
		if title != "" {
			args = append(args, "--force-media-title="+title)
		}
		if ua != "" {
			args = append(args, "--user-agent="+ua)
		}
		if referer != "" {
			args = append(args, "--referrer="+referer)
		}
		slices.Sort(other)
		for _, h := range other {
			args = append(args, "--http-header-fields-append="+h)
		}
		if queue == nil {
			args = append(args, "--", streamURL)
		} else {
			args = append(args, streamURL, "--}")
			if queue.After != "" {
				args = append(args, "--playlist="+queue.After)
			}
		}
	case "vlc":
		if title != "" {
			args = append(args, "--meta-title="+title)
		}
		if ua != "" {
			args = append(args, "--http-user-agent="+ua)
		}
		if referer != "" {
			args = append(args, "--http-referrer="+referer)
		}
		args = append(args, "--", streamURL)
	case "potplayer": // the address first, its /options after
		args = append([]string{streamURL}, opts...)
		if ua != "" {
			args = append(args, "/user_agent="+ua)
		}
		if referer != "" {
			args = append(args, "/referer="+referer)
		}
	default:
		args = append(args, streamURL)
	}
	return player.Path, args, nil
}

// Kind is the family whose options p takes: "mpv", "vlc", "potplayer", or
// "" for another program.
func (p externalPlayer) kind() string { return playerKind(p) }

func playerKind(p externalPlayer) string {
	id := strings.ToLower(p.ID)
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(p.Path, `\`, "/")))
	for _, k := range []string{"mpv", "vlc", "potplayer"} {
		if id == k || strings.HasPrefix(base, k) {
			return k
		}
	}
	return ""
}

// launchExternalPlayer starts the player without waiting for it to exit.
func launchExternalPlayer(player externalPlayer, streamURL, title string, headers map[string]string) error {
	bin, args, err := buildExternalPlayerArgs(player, streamURL, title, headers)
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("omniplay: launch %s: %w", extFirstNonEmpty(player.Name, player.ID, bin), err)
	}
	go cmd.Wait() // reap; the player outlives this call
	return nil
}
