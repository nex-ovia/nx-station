// nx-station: run Claude Code Remote Control servers for named "roots" (folders)
// on this device, so phone/web can start sessions in them. One config per
// device (~/.config/nx-station/config.toml); servers live in a hidden tmux
// session "rc"; launchd keeps always_on roots up.
//
//	nx-station setup [--device mini]           install binary, skill, launchd job; in a
//	                                          terminal it asks the device name, your claude.ai
//	                                          Project names, and a root (folder) per Project
//	nx-station device <name>                   rename this device
//	nx-station root add <name> <path> [--capacity 4] [--max 3] [--always-on] [--project "AIO"]
//	nx-station root set <name> [--path P] [--capacity N] [--max N] [--always-on=true|false]
//	nx-station root rm <name> | root list
//	nx-station projects ["Project A, Project B"]   save/show claude.ai Project names + suggested roots
//	nx-station list [root]                     servers and their state
//	nx-station trust|add|stop <root>[/<repo>]  e.g. add nexovia/genome
//	nx-station ensure                          start every always_on root that is down
//	nx-station log | log show [lines]
//
// Server names: root "nexovia" on device "mini" -> mini-nexovia;
// repo genome inside it -> mini-nexovia/genome. capacity = sessions per server,
// max_servers = repo servers allowed under one root at once.
// Logs: logfmt events in <log_dir>/nx-station.log (rotated at 1 MB, one .1 kept).
// Only `trust` writes ~/.claude.json (one documented key, backup first).
package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
)

//go:embed SKILL.md
var skillMD string

type Root struct {
	Name       string `toml:"name"`
	Path       string `toml:"path"`
	Capacity   int    `toml:"capacity"`
	MaxServers int    `toml:"max_servers"`
	AlwaysOn   bool   `toml:"always_on"`
	Project    string `toml:"project,omitempty"` // claude.ai Project this root matches
}

type Config struct {
	Device   string   `toml:"device"`
	LogDir   string   `toml:"log_dir,omitempty"`
	Projects []string `toml:"projects,omitempty"` // your claude.ai Project names
	Roots    []Root   `toml:"root"`
}

const (
	session = "rc"
	label   = "com.nex-ovia.nx-station"
)

var (
	safeName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	home, _  = os.UserHomeDir()
	lg       = slog.New(slog.NewTextHandler(os.Stderr, nil))
	logOK    bool
	logFile  string
	version  = "dev" // set by -ldflags "-X main.version=..."
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println("nx-station " + version)
		return
	}
	cfg := load()
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"list"}
	}
	logFile = filepath.Join(logDir(cfg), "nx-station.log")
	if args[0] == "log" {
		showLog(args[1:])
		return
	}
	startLog(cfg, args)

	switch args[0] {
	case "setup":
		fs := flag.NewFlagSet("setup", flag.ExitOnError)
		dev := fs.String("device", "", "device name")
		fs.Parse(args[1:])
		setup(cfg, *dev)
	case "device":
		need(args, 2, "device <name>")
		cfg.Device = name(args[1])
		save(cfg)
		done("device renamed to "+cfg.Device+" (restart servers to use the new names)", "device", cfg.Device)
	case "projects":
		projectsCmd(cfg, args[1:])
	case "root":
		need(args, 2, "root add|set|rm|list")
		rootCmd(cfg, args[1], args[2:])
	case "list":
		list(cfg, args[1:])
	case "trust", "add", "stop":
		need(args, 2, args[0]+" <root>[/<repo>]")
		t := resolve(cfg, args[1])
		switch args[0] {
		case "trust":
			trust(t.path)
		case "add":
			add(cfg, t)
		default:
			stop(t)
		}
	case "ensure":
		up := []string{}
		for _, r := range cfg.Roots {
			if !r.AlwaysOn {
				continue
			}
			t := resolve(cfg, r.Name)
			if len(serverPIDs(t.server)) == 0 {
				add(cfg, t)
			}
			up = append(up, t.server)
		}
		done("ensure: up "+strings.Join(up, ", "), "count", len(up))
	default:
		die("unknown command: " + args[0])
	}
}

// ---------- config ----------

func cfgPath() string { return filepath.Join(home, ".config", "nx-station", "config.toml") }

func load() Config {
	var c Config
	if _, err := os.Stat(cfgPath()); err == nil {
		if _, err := toml.DecodeFile(cfgPath(), &c); err != nil {
			die("config " + cfgPath() + ": " + err.Error())
		}
	}
	if c.Device == "" {
		host, _ := os.Hostname()
		c.Device = strings.ToLower(strings.Split(host, ".")[0])
	}
	return c
}

func save(c Config) {
	os.MkdirAll(filepath.Dir(cfgPath()), 0o700)
	f, err := os.OpenFile(cfgPath()+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		die(err.Error())
	}
	if err := toml.NewEncoder(f).Encode(c); err != nil {
		die(err.Error())
	}
	f.Close()
	if err := os.Rename(cfgPath()+".tmp", cfgPath()); err != nil {
		die(err.Error())
	}
}

// logDir: log_dir, else <first always_on root>/_logs (inside a session folder,
// so the claude.ai file viewer can open it), else ~/.local/state/nx-station.
func logDir(c Config) string {
	if c.LogDir != "" {
		return expand(c.LogDir)
	}
	for _, r := range c.Roots {
		if r.AlwaysOn {
			return filepath.Join(expand(r.Path), "_logs")
		}
	}
	return filepath.Join(home, ".local", "state", "nx-station")
}

func findRoot(c Config, n string) (int, *Root) {
	for i := range c.Roots {
		if c.Roots[i].Name == n {
			return i, &c.Roots[i]
		}
	}
	return -1, nil
}

func rootCmd(c Config, sub string, args []string) {
	switch sub {
	case "list":
		var ls []string
		for _, r := range c.Roots {
			ls = append(ls, fmt.Sprintf("%s=%s (cap %d, max %d, always_on %t)", r.Name, r.Path, r.Capacity, r.MaxServers, r.AlwaysOn))
			lg.Info("root", "name", r.Name, "path", r.Path, "capacity", r.Capacity, "max_servers", r.MaxServers, "always_on", r.AlwaysOn)
		}
		if len(ls) == 0 {
			ls = []string{"none (nx-station root add <name> <path>)"}
		}
		msg := "roots on " + c.Device + ": " + strings.Join(ls, "; ")
		if un := unmapped(c); len(un) > 0 {
			msg += " | Projects without a root: " + strings.Join(un, ", ")
		}
		done(msg, "count", len(c.Roots))
	case "add", "set":
		need(args, 1, "root "+sub+" <name> ...")
		n := name(args[0])
		i, r := findRoot(c, n)
		fs := flag.NewFlagSet("root", flag.ExitOnError)
		path := fs.String("path", "", "folder")
		capacity := fs.Int("capacity", 4, "sessions per server")
		max := fs.Int("max", 3, "repo servers allowed at once under this root")
		always := fs.Bool("always-on", false, "keep the root server running via launchd")
		project := fs.String("project", "", "claude.ai Project this root matches")
		rest := args[1:]
		if sub == "add" {
			if r != nil {
				die("root exists: " + n + " (use root set)")
			}
			need(args, 2, "root add <name> <path> [--capacity N] [--max N] [--always-on]")
			*path, rest = args[1], args[2:]
		}
		fs.Parse(rest)
		if sub == "add" {
			c.Roots = append(c.Roots, Root{Name: n, Capacity: *capacity, MaxServers: *max, AlwaysOn: *always})
			i, r = len(c.Roots)-1, &c.Roots[len(c.Roots)-1]
		} else if r == nil {
			die("no root " + n)
		}
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "capacity":
				r.Capacity = *capacity
			case "max":
				r.MaxServers = *max
			case "always-on":
				r.AlwaysOn = *always
			case "project":
				r.Project = *project
			}
		})
		if *path != "" {
			p, err := filepath.Abs(expand(*path))
			if st, e := os.Stat(p); err != nil || e != nil || !st.IsDir() {
				die("not a folder: " + *path)
			}
			r.Path = p
		}
		if r.Capacity < 1 || r.MaxServers < 0 {
			die("capacity must be >= 1 and max >= 0")
		}
		if r.Project == "" {
			for _, p := range c.Projects {
				if slug(p) == n {
					r.Project = p
				}
			}
		}
		c.Roots[i] = *r
		save(c)
		msg := fmt.Sprintf("root %s: %s -> %s (cap %d, max %d, always_on %t, project %q)", sub, n, r.Path, r.Capacity, r.MaxServers, r.AlwaysOn, r.Project)
		if r.Project == "" && len(c.Projects) > 0 {
			msg += "; tip: name roots after your Projects: " + strings.Join(projectSlugs(c), ", ")
		}
		done(msg, "root", n, "path", r.Path, "project", r.Project)
	case "rm":
		need(args, 1, "root rm <name>")
		i, r := findRoot(c, args[0])
		if r == nil {
			die("no root " + args[0])
		}
		c.Roots = append(c.Roots[:i], c.Roots[i+1:]...)
		save(c)
		done("root removed: "+args[0]+" (its running servers were not stopped)", "root", args[0])
	default:
		die("usage: root add|set|rm|list")
	}
}

// ---------- targets ----------

type target struct {
	root   Root
	repo   string // "" = the root folder itself
	path   string
	server string // claude rc --name
	window string // tmux window
	spawn  string
}

func resolve(c Config, s string) target {
	rn, repo, _ := strings.Cut(s, "/")
	_, r := findRoot(c, name(rn))
	if r == nil {
		die("no root " + rn + " (nx-station root list)")
	}
	t := target{root: *r, path: expand(r.Path), server: c.Device + "-" + r.Name, window: r.Name, spawn: "same-dir"}
	if isGit(t.path) {
		t.spawn = "worktree"
	}
	if repo != "" {
		t.repo = name(repo)
		t.path = filepath.Join(t.path, t.repo)
		if !isGit(t.path) {
			die(t.path + " is not a git repo")
		}
		t.server += "/" + t.repo
		t.window += "__" + t.repo
		t.spawn = "worktree"
	}
	return t
}

func name(s string) string {
	if !safeName.MatchString(s) || s == "." || s == ".." {
		die("invalid name: " + s)
	}
	return s
}

func isGit(p string) bool { _, err := os.Stat(filepath.Join(p, ".git")); return err == nil }

func expand(p string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// ---------- servers ----------

func list(c Config, args []string) {
	trusted := trustedSet()
	var up []string
	for _, r := range c.Roots {
		if len(args) > 0 && args[0] != r.Name {
			continue
		}
		names := []string{r.Name}
		ents, _ := os.ReadDir(expand(r.Path))
		for _, e := range ents {
			if e.IsDir() && safeName.MatchString(e.Name()) && isGit(filepath.Join(expand(r.Path), e.Name())) {
				names = append(names, r.Name+"/"+e.Name())
			}
		}
		for _, n := range names {
			t := resolve(c, n)
			pids := serverPIDs(t.server)
			state := "-"
			if len(pids) > 0 {
				state = "running"
			}
			if scr, err := tmux("capture-pane", "-p", "-t", session+":"+t.window, "-S", "-40"); err == nil {
				state = paneState(scr, t.path)
			}
			if len(pids) > 0 || trusted[t.path] {
				lg.Info("server state", "server", t.server, "path", t.path, "trusted", trusted[t.path], "state", state, "pid", strings.Join(pids, ","))
			}
			if len(pids) > 0 {
				up = append(up, t.server+"="+state)
			}
		}
	}
	if len(up) == 0 {
		up = []string{"none"}
	}
	done("servers: "+strings.Join(up, ", "), "count", len(up))
}

func add(c Config, t target) {
	if !trustedSet()[t.path] {
		die(t.path + " is not trusted. Run: nx-station trust " + strings.TrimPrefix(t.server, c.Device+"-") + "  (then add again)")
	}
	if pids := serverPIDs(t.server); len(pids) > 0 {
		state := "running"
		if scr, err := tmux("capture-pane", "-p", "-t", session+":"+t.window, "-S", "-40"); err == nil {
			state = paneState(scr, t.path)
		}
		if state != "NEEDS TRUST" {
			done("already started: "+t.server+", state: "+state, "server", t.server, "pid", strings.Join(pids, ","), "state", state)
			return
		}
		stop(t)
	}
	if t.repo != "" && t.root.MaxServers > 0 {
		running := countPIDs(c.Device + "-" + t.root.Name + "/")
		if running >= t.root.MaxServers {
			die(fmt.Sprintf("root %s already runs %d repo servers (max_servers %d); stop one first", t.root.Name, running, t.root.MaxServers), "root", t.root.Name)
		}
	}
	if _, err := tmux("has-session", "-t", session); err != nil {
		if out, err := tmux("new-session", "-d", "-s", session, "-n", "_"); err != nil {
			die("tmux: " + out)
		}
	}
	tmux("kill-window", "-t", session+":"+t.window) // leftover dead window
	rc := fmt.Sprintf("claude rc --name %s --spawn %s --capacity %d; echo \"[rc exited: $?]\"; sleep 600", t.server, t.spawn, t.root.Capacity)
	if out, err := tmux("new-window", "-d", "-t", session+":", "-n", t.window, "-c", t.path, rc); err != nil {
		die("tmux: " + out)
	}
	win := session + ":" + t.window
	// Trust is a human keypress or `trust`; Claude rejects keys sent by programs.
	for i := 0; i < 40; i++ {
		time.Sleep(500 * time.Millisecond)
		scr, _ := tmux("capture-pane", "-p", "-t", win, "-S", "-40")
		switch paneState(scr, t.path) {
		case "exited":
			die("server exited", "server", t.server, "window", win, "pane", tail(scr, 8))
		case "NEEDS TRUST":
			die("server waits for trust: run nx-station trust", "server", t.server, "window", win)
		case "connected":
			time.Sleep(2 * time.Second)
			scr, _ = tmux("capture-pane", "-p", "-t", win, "-S", "-40")
			pids := serverPIDs(t.server)
			if paneState(scr, t.path) != "connected" || len(pids) == 0 {
				die("server connected, then stopped", "server", t.server, "window", win, "pane", tail(scr, 8))
			}
			done("started "+t.server, "server", t.server, "pid", strings.Join(pids, ","), "window", win, "path", t.path, "spawn", t.spawn, "capacity", t.root.Capacity)
			return
		}
	}
	scr, _ := tmux("capture-pane", "-p", "-t", win, "-S", "-15")
	die("no Connected after 20s", "server", t.server, "window", win, "pane", tail(scr, 8))
}

func stop(t target) {
	pids := serverPIDs(t.server)
	if len(pids) == 0 {
		done("not running: "+t.server, "server", t.server)
		return
	}
	for _, s := range pids {
		var pid int
		fmt.Sscan(s, &pid)
		syscall.Kill(pid, syscall.SIGINT) // same as Ctrl+C
	}
	time.Sleep(2 * time.Second)
	tmux("kill-window", "-t", session+":"+t.window)
	done("stopped "+t.server, "server", t.server, "pid", strings.Join(pids, ","))
}

// paneState: newest status the server printed in its tmux window.
func paneState(scr, path string) string {
	marks := map[string]string{
		"Connected":                 "connected",
		"· Ready ·":                 "connected",
		"Trust " + path + "? [y/N]": "NEEDS TRUST",
		"[rc exited":                "exited",
	}
	best, at := "starting", -1
	for m, st := range marks {
		if i := strings.LastIndex(scr, m); i > at {
			best, at = st, i
		}
	}
	return best
}

func serverPIDs(server string) []string {
	pat := `^[^ ]*claude[^ ]* (rc|remote-control) --name "?` + regexp.QuoteMeta(server) + `"?( |$)`
	out, _ := exec.Command("pgrep", "-f", pat).Output()
	return strings.Fields(string(out))
}

func countPIDs(prefix string) int {
	out, _ := exec.Command("pgrep", "-f", `^[^ ]*claude[^ ]* (rc|remote-control) --name "?`+regexp.QuoteMeta(prefix)).Output()
	return len(strings.Fields(string(out)))
}

func tmux(args ...string) (string, error) {
	out, err := exec.Command("tmux", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// ---------- trust ----------

func claudeJSON() string { return filepath.Join(home, ".claude.json") }

func trustedSet() map[string]bool {
	var c struct {
		Projects map[string]struct {
			Trust bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	b, err := os.ReadFile(claudeJSON())
	if err != nil {
		die(err.Error())
	}
	if err := json.Unmarshal(b, &c); err != nil {
		die("parse ~/.claude.json: " + err.Error())
	}
	m := map[string]bool{}
	for p, v := range c.Projects {
		m[p] = v.Trust
	}
	return m
}

// trust sets the documented key projects[<path>].hasTrustDialogAccepted
// (code.claude.com/docs/en/permissions), after logging what the folder's
// project settings pre-approve. jq changes only that key; backup first.
func trust(path string) {
	if trustedSet()[path] {
		done("already trusted: "+path, "path", path)
		return
	}
	for _, f := range []string{"settings.json", "settings.local.json"} {
		b, err := os.ReadFile(filepath.Join(path, ".claude", f))
		if err != nil {
			continue
		}
		var st struct {
			Permissions struct{ Allow []string } `json:"permissions"`
			Hooks       map[string]any           `json:"hooks"`
		}
		json.Unmarshal(b, &st)
		for _, r := range st.Permissions.Allow {
			lg.Warn("trust enables", "path", path, "file", ".claude/"+f, "allow", r)
		}
		for h := range st.Hooks {
			lg.Warn("trust enables", "path", path, "file", ".claude/"+f, "hook", h)
		}
	}
	cfg := claudeJSON()
	orig, err := os.ReadFile(cfg)
	if err != nil {
		die(err.Error())
	}
	jq, err := exec.Command("jq", "--arg", "p", path,
		`.projects[$p] = ((.projects[$p] // {}) + {hasTrustDialogAccepted: true})`, cfg).Output()
	if err != nil || len(jq) < len(orig)/2 {
		die("jq failed; ~/.claude.json untouched")
	}
	if err := os.WriteFile(fmt.Sprintf("%s.bak.%d", cfg, time.Now().Unix()), orig, 0o600); err != nil {
		die(err.Error())
	}
	if err := os.WriteFile(cfg+".tmp", jq, 0o600); err != nil {
		die(err.Error())
	}
	if err := os.Rename(cfg+".tmp", cfg); err != nil {
		die(err.Error())
	}
	time.Sleep(3 * time.Second) // a running session may rewrite the file
	if !trustedSet()[path] {
		die("trust was overwritten by a running Claude session; run trust again", "path", path)
	}
	done("trusted "+path, "path", path)
}

// ---------- setup ----------

// setup installs this device: config, binary in ~/.local/bin, the skill,
// and a launchd job running `ensure` at login and every 5 minutes.
func setup(c Config, device string) {
	if device != "" {
		c.Device = name(device)
	} else if isTTY() {
		c = interview(c)
	}
	save(c)
	// Prefer the installed command (e.g. Homebrew's stable /opt/homebrew/bin
	// link, which survives upgrades); otherwise copy this binary to ~/.local/bin.
	bin, err := exec.LookPath("nx-station")
	if err != nil {
		bin = filepath.Join(home, ".local", "bin", "nx-station")
		os.MkdirAll(filepath.Dir(bin), 0o755)
		self, err := os.Executable()
		if err != nil {
			die("cannot locate own binary: " + err.Error())
		}
		if self != bin {
			b, err := os.ReadFile(self)
			if err != nil || os.WriteFile(bin, b, 0o755) != nil {
				die("could not copy binary to " + bin)
			}
		}
	}
	bin, _ = filepath.Abs(bin)
	skill := filepath.Join(home, ".claude", "skills", "nx-station", "SKILL.md")
	os.MkdirAll(filepath.Dir(skill), 0o755)
	if err := os.WriteFile(skill, []byte(skillMD), 0o644); err != nil {
		die(err.Error())
	}
	ld := logDir(c)
	os.MkdirAll(ld, 0o700)
	plist := filepath.Join(home, "Library", "LaunchAgents", label+".plist")
	body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key><array><string>%s</string><string>ensure</string></array>
  <key>EnvironmentVariables</key><dict>
    <key>PATH</key><string>%s/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>StartInterval</key><integer>300</integer>
  <key>StandardOutPath</key><string>%s/nx-station.launchd.log</string>
  <key>StandardErrorPath</key><string>%s/nx-station.launchd.log</string>
</dict></plist>
`, label, bin, home, ld, ld)
	if err := os.WriteFile(plist, []byte(body), 0o644); err != nil {
		die(err.Error())
	}
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	exec.Command("launchctl", "bootout", domain+"/"+label).Run()
	if out, err := exec.Command("launchctl", "bootstrap", domain, plist).CombinedOutput(); err != nil {
		die("launchctl bootstrap: " + string(out))
	}
	done("setup done for device "+c.Device+": binary, skill, launchd (ensure every 5 min)", "bin", bin, "skill", skill, "plist", plist)
}

// projectsCmd: `projects` shows your claude.ai Projects with suggested roots;
// `projects "A, B"` saves the list (for sessions, where setup can't ask).
func projectsCmd(c Config, args []string) {
	if len(args) > 0 {
		c.Projects = nil
		for _, x := range strings.Split(strings.Join(args, " "), ",") {
			if x = strings.TrimSpace(x); x != "" {
				c.Projects = append(c.Projects, x)
			}
		}
		save(c)
	}
	var sug []string
	for _, p := range unmapped(c) {
		g := guessFolder(slug(p))
		if g == "" {
			g = "<folder>"
		}
		sug = append(sug, fmt.Sprintf("%s -> nx-station root add %s %s", p, slug(p), g))
		lg.Info("project suggestion", "project", p, "root", slug(p), "folder", g)
	}
	msg := fmt.Sprintf("%d Projects, %d without a root", len(c.Projects), len(sug))
	if len(sug) > 0 {
		msg += ": " + strings.Join(sug, "; ")
	}
	done(msg, "projects", strings.Join(c.Projects, ","))
}

// interview asks for the device name, the claude.ai Project names, and one
// root per Project, suggesting a root name (Project slug) and a matching folder.
func interview(c Config) Config {
	in := bufio.NewReader(os.Stdin)
	c.Device = name(ask(in, "Device name (servers become <device>-<root>)", c.Device))
	fmt.Println("Your claude.ai Projects (claude.ai > Projects). Root names that match them keep phone, web and Projects consistent.")
	if p := ask(in, "Project names, comma-separated", strings.Join(c.Projects, ", ")); p != "" {
		c.Projects = nil
		for _, x := range strings.Split(p, ",") {
			if x = strings.TrimSpace(x); x != "" {
				c.Projects = append(c.Projects, x)
			}
		}
	}
	for _, p := range unmapped(c) {
		guess := guessFolder(slug(p))
		hint := "no folder found"
		if guess != "" {
			hint = "found " + guess
		}
		if !yes(ask(in, fmt.Sprintf("Add a root for Project %q on this device? (%s) y/N", p, hint), "n")) {
			continue
		}
		rn := name(ask(in, "  root name", slug(p)))
		path, _ := filepath.Abs(expand(ask(in, "  folder", guess)))
		if st, err := os.Stat(path); err != nil || !st.IsDir() {
			fmt.Println("  skipped: not a folder: " + path)
			continue
		}
		cp, _ := strconv.Atoi(ask(in, "  sessions per server", "4"))
		mx, _ := strconv.Atoi(ask(in, "  max repo servers at once", "3"))
		c.Roots = append(c.Roots, Root{Name: rn, Path: path, Capacity: max(cp, 1), MaxServers: max(mx, 0),
			AlwaysOn: yes(ask(in, "  keep always on? y/N", "n")), Project: p})
	}
	return c
}

func ask(in *bufio.Reader, q, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", q, def)
	} else {
		fmt.Printf("%s: ", q)
	}
	l, _ := in.ReadString('\n')
	if l = strings.TrimSpace(l); l == "" {
		return def
	}
	return l
}

func yes(s string) bool { return strings.HasPrefix(strings.ToLower(s), "y") }

func isTTY() bool { st, err := os.Stdin.Stat(); return err == nil && st.Mode()&os.ModeCharDevice != 0 }

// slug: "Ami Career" -> "ami-career".
func slug(s string) string {
	s = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(s), "-")
	return strings.Trim(s, "-")
}

func projectSlugs(c Config) []string {
	var out []string
	for _, p := range c.Projects {
		out = append(out, slug(p))
	}
	return out
}

func unmapped(c Config) []string {
	var out []string
	for _, p := range c.Projects {
		found := false
		for _, r := range c.Roots {
			found = found || r.Project == p || r.Name == slug(p)
		}
		if !found {
			out = append(out, p)
		}
	}
	return out
}

// guessFolder: a folder in $HOME whose slug equals, contains or is contained
// by the Project slug ("nex-ovia" matches ~/nex-ovia.com).
func guessFolder(sl string) string {
	ents, _ := os.ReadDir(home)
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || len(sl) < 3 {
			continue
		}
		f := slug(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if f == sl || (len(f) >= 3 && (strings.Contains(f, sl) || strings.Contains(sl, f))) {
			return filepath.Join(home, e.Name())
		}
	}
	return ""
}

func isFile(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

// ---------- logging ----------

func startLog(c Config, args []string) {
	os.MkdirAll(filepath.Dir(logFile), 0o700)
	rotate(logFile)
	rotate(filepath.Join(filepath.Dir(logFile), "nx-station.launchd.log"))
	f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	lg = slog.New(slog.NewTextHandler(f, nil)).With("run", fmt.Sprintf("%06x", time.Now().UnixNano()&0xffffff), "cmd", args[0], "device", c.Device)
	logOK = true
	lg.Info("run start", "args", strings.Join(args, " "), "pid", os.Getpid())
}

// done logs an INFO event and prints msg (+ log link) as the one stdout line.
func done(msg string, attrs ...any) {
	lg.Info(msg, attrs...)
	fmt.Println(msg + link())
}

func die(msg string, attrs ...any) {
	lg.Error(msg, attrs...)
	fmt.Fprintln(os.Stderr, "nx-station: "+strings.SplitN(msg, "\n", 2)[0]+link())
	os.Exit(1)
}

func link() string {
	if !logOK {
		return ""
	}
	return "  [nx-station.log](" + logFile + ")"
}

func need(args []string, n int, usage string) {
	if len(args) < n {
		die("usage: nx-station " + usage)
	}
}

func tail(scr string, n int) string {
	var ls []string
	for _, l := range strings.Split(scr, "\n") {
		if strings.TrimSpace(l) != "" {
			ls = append(ls, strings.TrimSpace(l))
		}
	}
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	return strings.Join(ls, " | ")
}

func rotate(p string) {
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		os.Rename(p, p+".1")
	}
}

// showLog: `log` prints only a link; `log show [n]` prints the last n events
// as a ```diff block so chat colours levels: "-" ERROR, "+" started/stopped/
// trusted, "!" WARN, " " INFO. Never writes to the log.
func showLog(args []string) {
	if len(args) == 0 {
		fmt.Println("[nx-station.log](" + logFile + ")")
		return
	}
	n := 20
	bad := args[0] != "show"
	if !bad && len(args) > 1 {
		_, err := fmt.Sscan(args[1], &n)
		bad = err != nil || n < 1 || n > 500
	}
	if bad {
		fmt.Fprintln(os.Stderr, "usage: nx-station log [show [lines 1-500]]")
		os.Exit(1)
	}
	b, err := os.ReadFile(logFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no log yet at "+logFile)
		os.Exit(1)
	}
	ls := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	fmt.Println("```diff")
	for _, l := range ls {
		fmt.Println(pretty(l))
	}
	fmt.Println("```")
	fmt.Println("[nx-station.log](" + logFile + ")")
}

func pretty(line string) string {
	kv, order := parseLogfmt(line)
	t := kv["time"]
	if len(t) >= 19 {
		t = t[11:19]
	}
	lvl, msg := kv["level"], kv["msg"]
	mark := " "
	switch {
	case lvl == "ERROR":
		mark = "-"
	case lvl == "WARN":
		mark = "!"
	case strings.HasPrefix(msg, "started") || strings.HasPrefix(msg, "stopped") || strings.HasPrefix(msg, "trusted"):
		mark = "+"
	}
	var extra []string
	for _, k := range order {
		switch k {
		case "time", "level", "msg", "run", "cmd", "device":
		default:
			v := kv[k]
			if strings.ContainsAny(v, " =") {
				v = `"` + v + `"`
			}
			extra = append(extra, k+"="+v)
		}
	}
	out := fmt.Sprintf("%s %s %-5s %s", mark, t, lvl, msg)
	if len(extra) > 0 {
		out += "  " + strings.Join(extra, " ")
	}
	return out
}

func parseLogfmt(line string) (map[string]string, []string) {
	kv := map[string]string{}
	var order []string
	for len(line) > 0 {
		line = strings.TrimLeft(line, " ")
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			break
		}
		k, rest := line[:eq], line[eq+1:]
		var v string
		if strings.HasPrefix(rest, `"`) {
			end := 1
			for end < len(rest) && !(rest[end] == '"' && rest[end-1] != '\\') {
				end++
			}
			v = strings.ReplaceAll(rest[1:min(end, len(rest))], `\"`, `"`)
			line = rest[min(end+1, len(rest)):]
		} else {
			sp := strings.IndexByte(rest, ' ')
			if sp < 0 {
				sp = len(rest)
			}
			v, line = rest[:sp], rest[sp:]
		}
		kv[k] = v
		order = append(order, k)
	}
	return kv, order
}
