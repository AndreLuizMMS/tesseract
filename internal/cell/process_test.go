package cell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"

	"github.com/andreluiz/tesseract/internal/engine/history"
)

// waitFor tries the condition until it succeeds or the deadline runs out.
func waitFor(t *testing.T, deadline time.Duration, condition func() bool) bool {
	t.Helper()
	limit := time.Now().Add(deadline)
	for time.Now().Before(limit) {
		if condition() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return condition()
}

func screenOf(c Cell) string {
	return strings.Join(c.Draw().Lines, "\n")
}

// pasteAndEnter does what the user does: pastes the command and then sends
// enter. The paste goes in marked as a paste, so the line break doesn't come
// along with the pasted text.
func pasteAndEnter(t *testing.T, c Cell, command string) {
	t.Helper()
	if err := c.Key(Keystroke{Paste: command}); err != nil {
		t.Fatalf("paste: %v", err)
	}
	if err := c.Key(Keystroke{Code: vt.KeyEnter}); err != nil {
		t.Fatalf("enter: %v", err)
	}
}

// TestBashShowsWhatWasTyped is the vertical slice: brings up a real shell,
// writes to it, and the engine's internal screen ends up containing the
// output.
func TestBashShowsWhatWasTyped(t *testing.T) {
	dir := t.TempDir()
	hist, err := history.Open(filepath.Join(dir, "hist.log"), history.DefaultCap)
	if err != nil {
		t.Fatalf("open history: %v", err)
	}
	defer hist.Close()

	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	if err := c.Spawn(Config{
		ID: "c1", Directory: dir, Name: "tests",
		History: hist, Columns: 60, Lines: 12,
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer c.Kill()

	if c.State() != Working {
		t.Fatalf("a live cell should be working, it's %q", c.State())
	}

	pasteAndEnter(t, c, "echo tesseract")
	if !waitFor(t, 2*time.Second, func() bool {
		return strings.Contains(screenOf(c), "tesseract")
	}) {
		t.Fatalf("the output didn't show up on the internal screen in 2s:\n%s", screenOf(c))
	}

	// What the cell produced also went to the history on disk.
	if !waitFor(t, 2*time.Second, func() bool {
		found, _ := hist.Search("tesseract")
		return len(found) > 0
	}) {
		t.Fatal("the output wasn't recorded in the history")
	}
}

// TestKilledCellBecomesStopped guarantees killing isn't the same as crashing.
func TestKilledCellBecomesStopped(t *testing.T) {
	dir := t.TempDir()
	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	if err := c.Spawn(Config{ID: "c1", Directory: dir, Columns: 40, Lines: 10}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if err := c.Kill(); err != nil {
		t.Fatalf("kill: %v", err)
	}
	if !waitFor(t, 2*time.Second, func() bool { return c.State() == Stopped }) {
		t.Fatalf("state after killing: %q, expected stopped", c.State())
	}
}

// TestProcessThatDiesOnItsOwnCrashes is the other end: nobody asked, and it
// went out on an error, so it crashed. One that leaves with exit 0 was told
// to leave (the shell's exit, the agent's /exit): that's stopped.
func TestProcessThatDiesOnItsOwnCrashes(t *testing.T) {
	for command, want := range map[string]State{"exit 3": Crashed, "exit": Stopped} {
		dir := t.TempDir()
		c, err := New("bash")
		if err != nil {
			t.Fatalf("manufacture cell: %v", err)
		}
		if err := c.Spawn(Config{ID: "c1", Directory: dir, Columns: 40, Lines: 10}); err != nil {
			t.Fatalf("spawn: %v", err)
		}
		defer c.Kill()

		pasteAndEnter(t, c, command)
		if !waitFor(t, 3*time.Second, func() bool { return c.State() == want }) {
			t.Fatalf("state after the shell ran %q: %q, expected %q", command, c.State(), want)
		}
	}
}

// TestSpawnInNonexistentDirectoryFails protects the engine from an invalid
// state.
func TestSpawnInNonexistentDirectoryFails(t *testing.T) {
	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	err = c.Spawn(Config{ID: "c1", Directory: filepath.Join(t.TempDir(), "does-not-exist"), Columns: 40, Lines: 10})
	if err == nil {
		t.Fatal("spawning in a nonexistent directory should fail")
	}
	if !strings.Contains(err.Error(), "directory is gone") {
		t.Fatalf("unclear error message: %v", err)
	}
}

// TestUnknownKind guarantees the registry is the only entry point.
func TestUnknownKind(t *testing.T) {
	if _, err := New("planilha"); err == nil {
		t.Fatal("a kind outside the registry should fail")
	}
}

// TestKeystrokeByKeystrokeReachesTheShell covers the TYPE mode path: a key
// that prints, a key with shift, and a special key.
func TestKeystrokeByKeystrokeReachesTheShell(t *testing.T) {
	dir := t.TempDir()
	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	if err := c.Spawn(Config{ID: "c1", Directory: dir, Columns: 60, Lines: 12}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer c.Kill()
	time.Sleep(300 * time.Millisecond) // let the shell draw the prompt

	for _, letter := range "echo Tesseract" {
		tap := Keystroke{Code: letter, Text: string(letter)}
		if letter >= 'A' && letter <= 'Z' {
			tap.Code = letter + 32
			tap.Mod = int(vt.ModShift)
		}
		if err := c.Key(tap); err != nil {
			t.Fatalf("key %q: %v", letter, err)
		}
	}
	if err := c.Key(Keystroke{Code: vt.KeyEnter}); err != nil {
		t.Fatalf("enter: %v", err)
	}

	if !waitFor(t, 3*time.Second, func() bool {
		return strings.Count(screenOf(c), "Tesseract") >= 2 // the command echo and the output
	}) {
		t.Fatalf("the uppercase letter or the enter got lost along the way:\n%s", screenOf(c))
	}
}

// TestScrollShowsThePast covers the mouse wheel: goes up through history and
// back to live.
func TestScrollShowsThePast(t *testing.T) {
	dir := t.TempDir()
	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	if err := c.Spawn(Config{ID: "c1", Directory: dir, Columns: 40, Lines: 8}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer c.Kill()

	pasteAndEnter(t, c, "for i in $(seq 1 40); do echo linha-$i; done")
	if !waitFor(t, 3*time.Second, func() bool {
		return strings.Contains(screenOf(c), "linha-40")
	}) {
		t.Fatalf("the output didn't finish coming out:\n%s", screenOf(c))
	}
	if strings.Contains(screenOf(c), "linha-1\n") {
		t.Fatal("with 8 lines on screen, the start should already have scrolled off")
	}

	c.Scroll(30, false)
	frame := c.Draw()
	if frame.Live {
		t.Fatal("after scrolling, the reading isn't live anymore")
	}
	if frame.Scroll != 30 {
		t.Fatalf("scroll came back %d, expected 30", frame.Scroll)
	}
	if !strings.Contains(strings.Join(frame.Lines, "\n"), "linha-1") {
		t.Fatalf("the past didn't show up when scrolling:\n%s", strings.Join(frame.Lines, "\n"))
	}

	c.Scroll(0, true)
	frame = c.Draw()
	if !frame.Live || frame.Scroll != 0 {
		t.Fatalf("esc should go back to live: %#v", frame)
	}
	if !strings.Contains(strings.Join(frame.Lines, "\n"), "linha-40") {
		t.Fatal("back to live, the end had to be on screen")
	}
}

// TestScrollPreservesStyle is the reading rule: scrolling shows the past the
// way it appeared, with color and bold, not as plain text.
func TestScrollPreservesStyle(t *testing.T) {
	dir := t.TempDir()
	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	if err := c.Spawn(Config{ID: "c1", Directory: dir, Columns: 40, Lines: 6}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer c.Kill()

	// Each line comes out green and bold, and then scrolls into history.
	pasteAndEnter(t, c, "for i in $(seq 1 30); do printf '\\033[1;32mverde-%s\\033[0m\\n' $i; done")
	if !waitFor(t, 3*time.Second, func() bool {
		return strings.Contains(screenOf(c), "verde-30")
	}) {
		t.Fatalf("the output didn't finish coming out:\n%s", screenOf(c))
	}

	c.Scroll(25, false)
	scrolled := strings.Join(c.Draw().Lines, "\n")
	if !strings.Contains(scrolled, "verde-2") {
		t.Fatalf("the past didn't show up when scrolling:\n%q", scrolled)
	}
	if !strings.Contains(scrolled, "\x1b[") {
		t.Fatalf("scrolling delivered text with no style at all:\n%q", scrolled)
	}
	if !strings.Contains(scrolled, "32") {
		t.Fatalf("the green color got lost while scrolling:\n%q", scrolled)
	}
}

// TestSpawnWithHistoryThatAsksTheTerminal is the regression for a real hang:
// replaying the history brings along questions the old program asked the
// terminal, and the internal screen answers them. Without something
// listening for those answers, the cell used to spawn stuck and the engine
// never opened the socket.
func TestSpawnWithHistoryThatAsksTheTerminal(t *testing.T) {
	dir := t.TempDir()
	hist, err := history.Open(filepath.Join(dir, "hist.log"), history.DefaultCap)
	if err != nil {
		t.Fatalf("open history: %v", err)
	}
	defer hist.Close()

	// Plenty of questions: device attributes, cursor position and modes.
	questions := strings.Repeat("\x1b[c\x1b[6n\x1b[>0c\x1b[?1049$p", 200)
	if _, err := hist.Write([]byte("old output\n" + questions)); err != nil {
		t.Fatalf("write history: %v", err)
	}

	spawned := make(chan error, 1)
	go func() {
		c, err := New("bash")
		if err != nil {
			spawned <- err
			return
		}
		err = c.Spawn(Config{ID: "c1", Directory: dir, History: hist, Columns: 60, Lines: 12})
		if err == nil {
			t.Cleanup(func() { c.Kill() })
		}
		spawned <- err
	}()

	select {
	case err := <-spawned:
		if err != nil {
			t.Fatalf("spawn: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the cell got stuck replaying a history with questions to the terminal")
	}
}

// TestResizingToTheSameSizeDoesNotClearTheScreen is the regression for a tab
// that used to show up blank: the internal screen was cleared by a resize
// that changed nothing, and the program in there had no reason to redraw.
func TestResizingToTheSameSizeDoesNotClearTheScreen(t *testing.T) {
	dir := t.TempDir()
	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	if err := c.Spawn(Config{ID: "c1", Directory: dir, Columns: 60, Lines: 12}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer c.Kill()

	pasteAndEnter(t, c, "echo mark-on-screen")
	if !waitFor(t, 3*time.Second, func() bool {
		return strings.Contains(screenOf(c), "mark-on-screen")
	}) {
		t.Fatalf("the output didn't show up:\n%s", screenOf(c))
	}

	if err := c.Resize(60, 12); err != nil {
		t.Fatalf("resize: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if !strings.Contains(screenOf(c), "mark-on-screen") {
		t.Fatalf("the same size shouldn't have cleared the screen:\n%s", screenOf(c))
	}
}

// TestStillScreenReturnsTheSameFrame pins down the stored portrait: drawing
// a cell that received nothing returns the exact same frame, and what
// arrived from the process afterward shows up all the same.
func TestStillScreenReturnsTheSameFrame(t *testing.T) {
	dir := t.TempDir()
	hist, err := history.Open(filepath.Join(dir, "hist.log"), history.DefaultCap)
	if err != nil {
		t.Fatalf("open history: %v", err)
	}
	defer hist.Close()

	c, err := New("bash")
	if err != nil {
		t.Fatalf("manufacture cell: %v", err)
	}
	if err := c.Spawn(Config{
		ID: "c1", Directory: dir, Name: "tests",
		History: hist, Columns: 60, Lines: 12,
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer c.Kill()

	pasteAndEnter(t, c, "echo primeiro")
	if !waitFor(t, 5*time.Second, func() bool { return strings.Contains(screenOf(c), "primeiro") }) {
		t.Fatalf("the shell didn't write to the screen: %s", screenOf(c))
	}

	// Nothing came in between one draw and the other: the two readings are
	// the same slice of lines, not two equal copies.
	before, after := c.Draw(), c.Draw()
	if len(before.Lines) == 0 || len(before.Lines) != len(after.Lines) {
		t.Fatalf("frames of different sizes: %d and %d", len(before.Lines), len(after.Lines))
	}
	if &before.Lines[0] != &after.Lines[0] {
		t.Fatal("a still screen should return the stored frame, not redraw")
	}

	// What arrives afterward has to show up: storing can't freeze the cell.
	pasteAndEnter(t, c, "echo segundo")
	if !waitFor(t, 5*time.Second, func() bool { return strings.Contains(screenOf(c), "segundo") }) {
		t.Fatalf("the stored frame froze the cell: %s", screenOf(c))
	}
}

// TestScrollbackRespectsTheCap — the lines a cell keeps above what's showing
// are its biggest cost in memory: each one stays in there fully styled, and
// the emulator's own default of ten thousand is around a hundred megabytes
// per cell. This pins the cap down end to end, from the config to the
// internal screen.
func TestScrollbackRespectsTheCap(t *testing.T) {
	dir := t.TempDir()
	chatty := filepath.Join(dir, "chatty")
	body := "#!/bin/sh\nfor i in $(seq 1 400); do echo linha-$i; done\nwhile true; do sleep 1; done\n"
	if err := os.WriteFile(chatty, []byte(body), 0o755); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	record, err := history.Open(filepath.Join(dir, "hist.log"), history.DefaultCap)
	if err != nil {
		t.Fatalf("open history: %v", err)
	}
	t.Cleanup(func() { record.Close() })

	agent := &Claude{}
	cfg := Config{
		ID: "c1", Directory: dir, Name: "cap", Columns: 40, Lines: 10,
		History: record, Scrollback: 25,
		Profiles: map[string]Profile{"claude": {Program: chatty}},
	}
	if err := agent.Spawn(cfg); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	t.Cleanup(func() { agent.Kill() })

	// Wait for the output to land: four hundred lines, a cap of twenty-five.
	if !waitFor(t, 5*time.Second, func() bool {
		return strings.Contains(screenOf(agent), "linha-400")
	}) {
		t.Fatalf("the agent should have produced its output:\n%s", screenOf(agent))
	}
	if above := agent.emulator.ScrollbackLen(); above > 25 {
		t.Fatalf("the internal screen kept %d lines above, the cap is 25", above)
	}
}

// TestTitleWithAStarDoesNotSpillOntoTheScreen is Claude Code's own start:
// it names the window "✳ Claude Code" and draws its header. The star's
// second byte ended the title early and the rest was typed over the header
// ("Claude CodClaude█Code"). The title arrives whole, or cut anywhere.
func TestTitleWithAStarDoesNotSpillOntoTheScreen(t *testing.T) {
	const start = "\x1b[?2004h\x1b]0;✳ Claude Code\x07\x1b[91m ▐\x1b[40m▛███▛█\x1b[12G\x1b[39m\x1b[49m\x1b[1mClaude\x1b[19GCode\x1b[24G\x1b[22mv2.1.295\r\n" +
		"\x1b]2;título\x1b\\second line ✳ stays\r\n"
	for cut := 0; cut <= len(start); cut++ {
		screen := vt.NewSafeEmulator(60, 4)
		go func() {
			answers := make([]byte, 1024)
			for {
				if _, err := screen.Read(answers); err != nil {
					return
				}
			}
		}()
		var guard titleGuard
		_, _ = screen.Write(guard.clean([]byte(start[:cut])))
		_, _ = screen.Write(guard.clean([]byte(start[cut:])))
		lines := strings.Split(screen.String(), "\n")
		first, second := strings.TrimRight(lines[0], " "), strings.TrimRight(lines[1], " ")
		_ = screen.Close()
		if first != " ▐▛███▛█   Claude Code v2.1.295" || second != "second line ✳ stays" {
			t.Fatalf("cut at byte %d, the screen shows %q and %q", cut, first, second)
		}
	}
}

// TestModifiedEnterBreaksTheLine: ctrl+enter and shift+enter reach the
// program as a line feed (ctrl+j), the new line Claude Code takes; a plain
// enter is still a carriage return, which submits.
func TestModifiedEnterBreaksTheLine(t *testing.T) {
	for _, c := range []struct {
		code rune
		mod  int
		want string
	}{
		{vt.KeyEnter, 0, "\r"},
		{vt.KeyEnter, int(vt.ModCtrl), "\n"},
		{vt.KeyEnter, int(vt.ModShift), "\n"},
		{vt.KeyBackspace, int(vt.ModAlt), "\x1b\x7f"},
		{vt.KeyBackspace, int(vt.ModAlt | vt.ModCtrl), "\x1b\x7f"},
		// NumLock and CapsLock come along on esc and the arrows.
		{vt.KeyEscape, int(uv.ModNumLock), "\x1b"},
		{vt.KeyEscape, int(uv.ModCapsLock), "\x1b"},
		{vt.KeyUp, int(uv.ModNumLock), "\x1b[A"},
	} {
		screen := vt.NewSafeEmulator(20, 2)
		p := &Process{emulator: screen}
		got := make(chan string, 1)
		go func() {
			buf := make([]byte, 16)
			n, _ := screen.Read(buf)
			got <- string(buf[:n])
		}()
		if err := p.Key(Keystroke{Code: c.code, Mod: c.mod}); err != nil {
			t.Fatalf("mod %d: %v", c.mod, err)
		}
		select {
		case sent := <-got:
			if sent != c.want {
				t.Fatalf("mod %d sent %q, want %q", c.mod, sent, c.want)
			}
		case <-time.After(time.Second):
			t.Fatalf("mod %d sent nothing", c.mod)
		}
		_ = screen.Close()
	}
}

// TestHyperlinkKeepsItsAddress: an OSC 8 with parameters (Claude Code sends
// id=…) comes out of the internal screen with the address in the address's
// place — swapped, the outer terminal opens "id=…" instead of the link.
func TestHyperlinkKeepsItsAddress(t *testing.T) {
	screen := vt.NewSafeEmulator(40, 2)
	defer screen.Close()
	_, _ = screen.Write([]byte("\x1b]8;id=1g08k;https://example.com/a\x1b\\link\x1b]8;;\x1b\\"))
	if drawn := screen.Render(); !strings.Contains(drawn, "8;id=1g08k;https://example.com/a") {
		t.Fatalf("the link lost its address: %q", drawn)
	}
}
